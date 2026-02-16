package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"buildserver/internal/config"
	"buildserver/internal/queue"
	"buildserver/internal/store"

	"github.com/go-chi/chi/v5"
)

type Response struct {
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
	Meta  *Meta       `json:"meta,omitempty"`
}

type Meta struct {
	Page  int `json:"page,omitempty"`
	Limit int `json:"limit,omitempty"`
	Total int `json:"total,omitempty"`
}

type Handler struct {
	queue     *queue.Queue
	store     *store.Store
	projects  map[string]*config.ProjectGroup
	serverCfg *config.ServerConfig
}

func NewHandler(q *queue.Queue, s *store.Store, projects map[string]*config.ProjectGroup, cfg *config.ServerConfig) *Handler {
	return &Handler{
		queue:     q,
		store:     s,
		projects:  projects,
		serverCfg: cfg,
	}
}

func respondJSON(w http.ResponseWriter, status int, resp Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(resp)
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, Response{
		Data: map[string]string{"status": "ok"},
	})
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	todayBuilds, totalBuilds, successRate, err := h.store.GetOverallStats()
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: err.Error(),
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: map[string]interface{}{
			"today_builds": todayBuilds,
			"total_builds": totalBuilds,
			"success_rate": successRate,
		},
	})
}

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	projects := []map[string]interface{}{}

	for name, group := range h.projects {
		lastBuild, _ := h.store.GetLastSuccessfulBuild(name)

		components := []map[string]interface{}{}
		for _, comp := range group.Components {
			components = append(components, map[string]interface{}{
				"name":       comp.Name,
				"type":       comp.Type,
				"source_dir": comp.SourceDir,
				"output_dir": comp.OutputDir,
				"branch":     comp.Branch,
			})
		}

		projectData := map[string]interface{}{
			"name":        name,
			"description": group.Project.Description,
			"tags":        group.Project.Tags,
			"components":  components,
		}

		if lastBuild != nil {
			projectData["last_build"] = lastBuild
		}

		projects = append(projects, projectData)
	}

	respondJSON(w, http.StatusOK, Response{
		Data: projects,
	})
}

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	group, ok := h.projects[name]
	if !ok {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "project not found",
		})
		return
	}

	total, success, failed, avgDuration, _ := h.store.GetProjectStats(name)
	lastBuild, _ := h.store.GetLastSuccessfulBuild(name)

	components := []map[string]interface{}{}
	for _, comp := range group.Components {
		components = append(components, map[string]interface{}{
			"name":       comp.Name,
			"type":       comp.Type,
			"source_dir": comp.SourceDir,
			"output_dir": comp.OutputDir,
			"branch":     comp.Branch,
		})
	}

	projectData := map[string]interface{}{
		"name":        name,
		"description": group.Project.Description,
		"tags":        group.Project.Tags,
		"components":  components,
		"stats": map[string]interface{}{
			"total":        total,
			"success":      success,
			"failed":       failed,
			"avg_duration": avgDuration,
		},
	}

	if lastBuild != nil {
		projectData["last_build"] = lastBuild
	}

	respondJSON(w, http.StatusOK, Response{
		Data: projectData,
	})
}

func (h *Handler) TriggerBuild(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	group, ok := h.projects[name]
	if !ok {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "project not found",
		})
		return
	}

	var body struct {
		Components []string `json:"components"`
		Branch     string   `json:"branch"`
	}

	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}

	buildIDs := []string{}

	componentsTouild := body.Components
	if len(componentsTouild) == 0 {
		for _, comp := range group.Components {
			componentsTouild = append(componentsTouild, comp.Name)
		}
	}

	for _, compName := range componentsTouild {
		buildID, err := h.queue.Enqueue(name, compName, body.Branch, "api")
		if err != nil {
			continue
		}
		buildIDs = append(buildIDs, buildID)
	}

	if len(buildIDs) == 0 {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: "failed to queue any builds",
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: map[string]interface{}{
			"build_ids": buildIDs,
			"status":    "queued",
			"count":     len(buildIDs),
		},
	})
}

func (h *Handler) TriggerGroupBuild(w http.ResponseWriter, r *http.Request) {
	group := chi.URLParam(r, "group")

	projects, ok := h.serverCfg.Groups[group]
	if !ok {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "group not found",
		})
		return
	}

	buildIDs := []string{}

	for _, projectName := range projects {
		projectGroup, ok := h.projects[projectName]
		if !ok {
			continue
		}

		for _, comp := range projectGroup.Components {
			buildID, err := h.queue.Enqueue(projectName, comp.Name, "", "api")
			if err != nil {
				continue
			}
			buildIDs = append(buildIDs, buildID)
		}
	}

	respondJSON(w, http.StatusOK, Response{
		Data: map[string]interface{}{
			"group":     group,
			"builds":    buildIDs,
			"triggered": len(buildIDs),
		},
	})
}

func (h *Handler) ListBuilds(w http.ResponseWriter, r *http.Request) {
	projectName := r.URL.Query().Get("project")
	status := r.URL.Query().Get("status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	builds, total, err := h.store.ListBuilds(projectName, status, page, limit)
	if err != nil {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: err.Error(),
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: builds,
		Meta: &Meta{
			Page:  page,
			Limit: limit,
			Total: total,
		},
	})
}

func (h *Handler) GetBuild(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "build not found",
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: build,
	})
}

func (h *Handler) GetBuildLogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		http.Error(w, "build not found", http.StatusNotFound)
		return
	}

	if build.LogFile == "" {
		http.Error(w, "log file not available", http.StatusNotFound)
		return
	}

	logFile, err := os.Open(build.LogFile)
	if err != nil {
		http.Error(w, "failed to open log file", http.StatusInternalServerError)
		return
	}
	defer logFile.Close()

	w.Header().Set("Content-Type", "text/plain")
	io.Copy(w, logFile)
}

func (h *Handler) CancelBuild(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.queue.Cancel(id); err != nil {
		respondJSON(w, http.StatusBadRequest, Response{
			Error: err.Error(),
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: map[string]string{
			"status": "cancelled",
		},
	})
}

func (h *Handler) RollbackBuild(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "build not found",
		})
		return
	}

	if build.Status != "success" {
		respondJSON(w, http.StatusBadRequest, Response{
			Error: "can only rollback successful builds",
		})
		return
	}

	if build.ArtifactPath == "" {
		respondJSON(w, http.StatusBadRequest, Response{
			Error: "no artifacts available for this build",
		})
		return
	}

	group, ok := h.projects[build.ProjectName]
	if !ok {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "project not found",
		})
		return
	}

	var component *config.Component
	for i := range group.Components {
		if group.Components[i].Name == build.ComponentName {
			component = &group.Components[i]
			break
		}
	}

	if component == nil || component.OutputDir == "" {
		respondJSON(w, http.StatusNotFound, Response{
			Error: "component not found",
		})
		return
	}

	if err := os.RemoveAll(component.OutputDir); err != nil {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: fmt.Sprintf("failed to clear output dir: %v", err),
		})
		return
	}

	if err := os.MkdirAll(component.OutputDir, 0755); err != nil {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: fmt.Sprintf("failed to create output dir: %v", err),
		})
		return
	}

	if err := copyDir(build.ArtifactPath, component.OutputDir); err != nil {
		respondJSON(w, http.StatusInternalServerError, Response{
			Error: fmt.Sprintf("failed to restore artifacts: %v", err),
		})
		return
	}

	respondJSON(w, http.StatusOK, Response{
		Data: map[string]string{
			"status":   "rolled back",
			"build_id": id,
		},
	})
}

func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	sanitizedConfig := map[string]interface{}{
		"server": map[string]interface{}{
			"host":                h.serverCfg.Server.Host,
			"port":                h.serverCfg.Server.Port,
			"max_parallel_builds": h.serverCfg.Server.MaxParallelBuilds,
			"build_timeout":       h.serverCfg.Server.BuildTimeout,
		},
		"auth": map[string]interface{}{
			"enabled": h.serverCfg.Auth.Enabled,
		},
		"rollback": map[string]interface{}{
			"keep_last": h.serverCfg.Rollback.KeepLast,
		},
	}

	respondJSON(w, http.StatusOK, Response{
		Data: sanitizedConfig,
	})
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
