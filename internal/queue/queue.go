package queue

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"buildserver/internal/builder"
	"buildserver/internal/config"
	"buildserver/internal/git"
	"buildserver/internal/logging"
	"buildserver/internal/store"

	"github.com/google/uuid"
)

type Queue struct {
	maxParallel int
	store       *store.Store
	projects    map[string]*config.ProjectGroup
	serverCfg   *config.ServerConfig

	mu           sync.RWMutex
	running      map[string]context.CancelFunc
	queueChan    chan *queueItem
	workerWg     sync.WaitGroup
	shutdownChan chan struct{}
}

type queueItem struct {
	buildID       string
	projectName   string
	componentName string
	branch        string
	triggeredBy   string
}

func New(maxParallel int, store *store.Store, projects map[string]*config.ProjectGroup, cfg *config.ServerConfig) *Queue {
	q := &Queue{
		maxParallel:  maxParallel,
		store:        store,
		projects:     projects,
		serverCfg:    cfg,
		running:      make(map[string]context.CancelFunc),
		queueChan:    make(chan *queueItem, 100),
		shutdownChan: make(chan struct{}),
	}

	for i := 0; i < maxParallel; i++ {
		q.workerWg.Add(1)
		go q.worker()
	}

	return q
}

func (q *Queue) Shutdown() {
	close(q.shutdownChan)
	close(q.queueChan)
	q.workerWg.Wait()
}

func (q *Queue) Enqueue(projectName, componentName, branch, triggeredBy string) (string, error) {
	projectGroup, ok := q.projects[projectName]
	if !ok {
		return "", fmt.Errorf("project not found: %s", projectName)
	}

	var component *config.Component
	for i := range projectGroup.Components {
		if projectGroup.Components[i].Name == componentName {
			component = &projectGroup.Components[i]
			break
		}
	}

	if component == nil {
		return "", fmt.Errorf("component not found: %s in project %s", componentName, projectName)
	}

	if branch == "" {
		branch = component.Branch
	}

	buildID := uuid.New().String()

	build := &store.Build{
		ID:            buildID,
		ProjectName:   projectName,
		ComponentName: componentName,
		Status:        "queued",
		Branch:        branch,
		TriggeredBy:   triggeredBy,
		CreatedAt:     time.Now(),
	}

	if err := q.store.CreateBuild(build); err != nil {
		return "", fmt.Errorf("failed to create build record: %w", err)
	}

	q.queueChan <- &queueItem{
		buildID:       buildID,
		projectName:   projectName,
		componentName: componentName,
		branch:        branch,
		triggeredBy:   triggeredBy,
	}

	return buildID, nil
}

func (q *Queue) Cancel(buildID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	cancel, ok := q.running[buildID]
	if !ok {
		return fmt.Errorf("build not running")
	}

	cancel()

	build, err := q.store.GetBuild(buildID)
	if err != nil {
		return err
	}

	build.Status = "cancelled"
	build.FinishedAt = time.Now()
	build.DurationSecs = int(build.FinishedAt.Sub(build.StartedAt).Seconds())

	return q.store.UpdateBuild(build)
}

func (q *Queue) GetStatus(buildID string) (*store.Build, error) {
	return q.store.GetBuild(buildID)
}

func (q *Queue) IsRunning(projectName string) bool {
	q.mu.RLock()
	defer q.mu.RUnlock()

	for buildID := range q.running {
		build, err := q.store.GetBuild(buildID)
		if err == nil && build.ProjectName == projectName {
			return true
		}
	}

	return false
}

func (q *Queue) worker() {
	defer q.workerWg.Done()

	for {
		select {
		case <-q.shutdownChan:
			return
		case item, ok := <-q.queueChan:
			if !ok {
				return
			}
			q.processBuild(item)
		}
	}
}

func (q *Queue) processBuild(item *queueItem) {
	ctx, cancel := context.WithTimeout(context.Background(), q.serverCfg.GetBuildTimeout())
	defer cancel()

	q.mu.Lock()
	q.running[item.buildID] = cancel
	q.mu.Unlock()

	defer func() {
		q.mu.Lock()
		delete(q.running, item.buildID)
		q.mu.Unlock()
	}()

	build, err := q.store.GetBuild(item.buildID)
	if err != nil {
		return
	}

	projectGroup, ok := q.projects[item.projectName]
	if !ok {
		build.Status = "failed"
		build.FinishedAt = time.Now()
		q.store.UpdateBuild(build)
		return
	}

	var component *config.Component
	for i := range projectGroup.Components {
		if projectGroup.Components[i].Name == item.componentName {
			component = &projectGroup.Components[i]
			break
		}
	}

	if component == nil {
		build.Status = "failed"
		build.FinishedAt = time.Now()
		q.store.UpdateBuild(build)
		return
	}

	build.Status = "running"
	build.StartedAt = time.Now()

	logFile := filepath.Join(q.serverCfg.Paths.LogDir, "builds", fmt.Sprintf("%s_%s_%s.log",
		logging.SanitizeProjectName(item.projectName),
		logging.SanitizeProjectName(item.componentName),
		build.StartedAt.Format("20060102_150405")))

	build.LogFile = logFile

	if err := q.store.UpdateBuild(build); err != nil {
		return
	}

	if component.SourceDir != "" {
		hash, message, err := git.GetLastCommit(component.SourceDir)
		if err == nil {
			build.GitCommit = hash
			build.GitMessage = message
			q.store.UpdateBuild(build)
		}
	}

	success := q.runBuild(ctx, component, build)

	build.FinishedAt = time.Now()
	build.DurationSecs = int(build.FinishedAt.Sub(build.StartedAt).Seconds())

	if success {
		build.Status = "success"

		if q.serverCfg.Rollback.KeepLast > 0 && component.OutputDir != "" {
			artifactPath := filepath.Join(q.serverCfg.Rollback.ArtifactsDir, item.projectName, item.componentName, item.buildID)
			if err := q.saveArtifacts(component.OutputDir, artifactPath); err == nil {
				build.ArtifactPath = artifactPath
			}

			q.cleanupOldArtifacts(item.projectName, item.componentName)
		}
	} else {
		build.Status = "failed"
	}

	q.store.UpdateBuild(build)
}

func (q *Queue) runBuild(ctx context.Context, component *config.Component, build *store.Build) bool {
	if err := os.MkdirAll(filepath.Dir(build.LogFile), 0755); err != nil {
		return false
	}

	logFile, err := os.Create(build.LogFile)
	if err != nil {
		return false
	}
	defer logFile.Close()

	logger := slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	b, err := builder.Get(component.Type)
	if err != nil {
		logger.Error("failed to get builder", "error", err)
		return false
	}

	if err := b.Build(ctx, component, logger); err != nil {
		logger.Error("build failed", "error", err)
		return false
	}

	return true
}

func (q *Queue) saveArtifacts(outputDir, artifactPath string) error {
	if err := os.MkdirAll(artifactPath, 0755); err != nil {
		return err
	}

	return copyDir(outputDir, artifactPath)
}

func (q *Queue) cleanupOldArtifacts(projectName, componentName string) {
	if q.serverCfg.Rollback.KeepLast <= 0 {
		return
	}

	builds, _, err := q.store.ListBuilds(projectName, "success", 1, 1000)
	if err != nil {
		return
	}

	componentBuilds := []store.Build{}
	for _, b := range builds {
		if b.ComponentName == componentName {
			componentBuilds = append(componentBuilds, b)
		}
	}

	if len(componentBuilds) <= q.serverCfg.Rollback.KeepLast {
		return
	}

	for i := q.serverCfg.Rollback.KeepLast; i < len(componentBuilds); i++ {
		if componentBuilds[i].ArtifactPath != "" {
			os.RemoveAll(componentBuilds[i].ArtifactPath)
			componentBuilds[i].ArtifactPath = ""
			q.store.UpdateBuild(&componentBuilds[i])
		}
	}
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := os.MkdirAll(dstPath, 0755); err != nil {
				return err
			}
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
	}

	return nil
}

func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}
