package web

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"buildserver/internal/config"
	"buildserver/internal/queue"
	"buildserver/internal/store"
	"buildserver/internal/system"
	"buildserver/web"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	queue      *queue.Queue
	store      *store.Store
	projects   map[string]*config.ProjectGroup
	serverCfg  *config.ServerConfig
	configPath string
	pages      map[string]*template.Template
	partials   *template.Template
}

func NewHandler(q *queue.Queue, s *store.Store, projects map[string]*config.ProjectGroup, cfg *config.ServerConfig, configPath string) (*Handler, error) {
	pages := map[string]*template.Template{}

	funcMap := template.FuncMap{
		"formatBytes": formatBytes,
	}

	pageFiles := []string{
		"templates/dashboard.html",
		"templates/projects.html",
		"templates/project_detail.html",
		"templates/build_detail.html",
		"templates/settings.html",
		"templates/security.html",
		"templates/analytics.html",
		"templates/system.html",
	}

	for _, page := range pageFiles {
		tmpl, err := template.New("").Funcs(funcMap).ParseFS(web.TemplateFS, "templates/layout.html", page)
		if err != nil {
			return nil, fmt.Errorf("failed to parse %s: %w", page, err)
		}
		pages[page] = tmpl
	}

	partials, err := template.ParseFS(web.TemplateFS, "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to parse partials: %w", err)
	}

	return &Handler{
		queue:      q,
		store:      s,
		projects:   projects,
		serverCfg:  cfg,
		configPath: configPath,
		pages:      pages,
		partials:   partials,
	}, nil
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	h.render(w, "templates/dashboard.html", nil)
}

func (h *Handler) Projects(w http.ResponseWriter, r *http.Request) {
	type ProjectData struct {
		Name           string
		Description    string
		ComponentCount int
		Types          []string
	}

	projects := []ProjectData{}

	for name, group := range h.projects {
		typeMap := make(map[string]bool)
		for _, comp := range group.Components {
			typeMap[comp.Type] = true
		}

		types := []string{}
		for t := range typeMap {
			types = append(types, t)
		}

		projects = append(projects, ProjectData{
			Name:           name,
			Description:    group.Project.Description,
			ComponentCount: len(group.Components),
			Types:          types,
		})
	}

	data := map[string]interface{}{
		"Projects": projects,
	}

	h.render(w, "templates/projects.html", data)
}

func (h *Handler) ProjectDetail(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	group, ok := h.projects[name]
	if !ok {
		http.Error(w, "Project not found", http.StatusNotFound)
		return
	}

	total, success, failed, avgDuration, _ := h.store.GetProjectStats(name)
	builds, _, _ := h.store.ListBuilds(name, "", 1, 20)

	type ComponentData struct {
		Name      string
		Type      string
		SourceDir string
		OutputDir string
	}

	components := []ComponentData{}
	for _, comp := range group.Components {
		components = append(components, ComponentData{
			Name:      comp.Name,
			Type:      comp.Type,
			SourceDir: comp.SourceDir,
			OutputDir: comp.OutputDir,
		})
	}

	data := map[string]interface{}{
		"Project": map[string]interface{}{
			"Name":        name,
			"Description": group.Project.Description,
		},
		"Components": components,
		"Stats": map[string]interface{}{
			"Total":       total,
			"Success":     success,
			"Failed":      failed,
			"AvgDuration": avgDuration,
		},
		"Builds": builds,
	}

	h.render(w, "templates/project_detail.html", data)
}

func (h *Handler) BuildDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		http.Error(w, "Build not found", http.StatusNotFound)
		return
	}

	data := map[string]interface{}{
		"Build": build,
	}

	h.render(w, "templates/build_detail.html", data)
}

func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"Config": map[string]interface{}{
			"Host":              h.serverCfg.Server.Host,
			"Port":              h.serverCfg.Server.Port,
			"MaxParallelBuilds": h.serverCfg.Server.MaxParallelBuilds,
			"BuildTimeout":      h.serverCfg.Server.BuildTimeout,
			"LogLevel":          h.serverCfg.Server.LogLevel,
			"AuthEnabled":       h.serverCfg.Auth.Enabled,
			"APIKey":            h.serverCfg.Auth.APIKey,
			"KeepLast":          h.serverCfg.Rollback.KeepLast,
		},
	}

	h.render(w, "templates/settings.html", data)
}

func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	todayBuilds, totalBuilds, successRate, _ := h.store.GetOverallStats()

	builds, _, _ := h.store.ListBuilds("", "failed", 1, 10)

	projectBuildCounts := make(map[string]int)
	for name := range h.projects {
		total, _, _, _, _ := h.store.GetProjectStats(name)
		projectBuildCounts[name] = total
	}

	data := map[string]interface{}{
		"Stats": map[string]interface{}{
			"TodayBuilds": todayBuilds,
			"TotalBuilds": totalBuilds,
			"SuccessRate": successRate,
		},
		"ProjectBuildCounts": projectBuildCounts,
		"RecentFailures":     builds,
	}

	h.render(w, "templates/analytics.html", data)
}

func (h *Handler) System(w http.ResponseWriter, r *http.Request) {
	sysInfo, err := system.GetSystemInfo()
	if err != nil {
		http.Error(w, "Failed to get system info", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"SystemInfo": sysInfo,
	}
	h.render(w, "templates/system.html", data)
}

func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	h.serverCfg.Server.Host = r.FormValue("host")

	if port := r.FormValue("port"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			h.serverCfg.Server.Port = p
		}
	}

	if maxBuilds := r.FormValue("max_parallel_builds"); maxBuilds != "" {
		if m, err := strconv.Atoi(maxBuilds); err == nil {
			h.serverCfg.Server.MaxParallelBuilds = m
		}
	}

	h.serverCfg.Server.BuildTimeout = r.FormValue("build_timeout")
	h.serverCfg.Server.LogLevel = r.FormValue("log_level")

	h.serverCfg.Auth.Enabled = r.FormValue("auth_enabled") == "true"
	if h.serverCfg.Auth.Enabled {
		h.serverCfg.Auth.APIKey = r.FormValue("api_key")
	}

	if keepLast := r.FormValue("keep_last"); keepLast != "" {
		if k, err := strconv.Atoi(keepLast); err == nil {
			h.serverCfg.Rollback.KeepLast = k
		}
	}

	if err := h.serverCfg.SaveToFile(h.configPath); err != nil {
		http.Error(w, "Failed to save settings: "+err.Error(), http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (h *Handler) Security(w http.ResponseWriter, r *http.Request) {
	h.render(w, "templates/security.html", nil)
}

func (h *Handler) TriggerBuild(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	group, ok := h.projects[name]
	if !ok {
		http.Error(w, "Project not found", http.StatusNotFound)
		return
	}

	r.ParseForm()
	components := r.Form["components"]

	if len(components) == 0 {
		for _, comp := range group.Components {
			components = append(components, comp.Name)
		}
	}

	for _, compName := range components {
		h.queue.Enqueue(name, compName, "", "web")
	}

	http.Redirect(w, r, "/projects/"+name, http.StatusSeeOther)
}

func (h *Handler) CancelBuild(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.queue.Cancel(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	http.Redirect(w, r, "/builds/"+id, http.StatusSeeOther)
}

func (h *Handler) RollbackBuild(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		http.Error(w, "Build not found", http.StatusNotFound)
		return
	}

	if build.Status != "success" || build.ArtifactPath == "" {
		http.Error(w, "Cannot rollback this build", http.StatusBadRequest)
		return
	}

	group, ok := h.projects[build.ProjectName]
	if !ok {
		http.Error(w, "Project not found", http.StatusNotFound)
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
		http.Error(w, "Component not found", http.StatusNotFound)
		return
	}

	if err := os.RemoveAll(component.OutputDir); err != nil {
		http.Error(w, "Failed to clear output dir", http.StatusInternalServerError)
		return
	}

	if err := os.MkdirAll(component.OutputDir, 0755); err != nil {
		http.Error(w, "Failed to create output dir", http.StatusInternalServerError)
		return
	}

	if err := copyDir(build.ArtifactPath, component.OutputDir); err != nil {
		http.Error(w, "Failed to restore artifacts", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/builds/"+id, http.StatusSeeOther)
}

func (h *Handler) PartialRecentBuilds(w http.ResponseWriter, r *http.Request) {
	builds, _, _ := h.store.ListBuilds("", "", 1, 10)

	data := map[string]interface{}{
		"Builds": builds,
	}

	h.renderPartial(w, "recent_builds.html", data)
}

func (h *Handler) PartialBuildLog(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		w.Write([]byte("<div class=\"text-gray-400\">Build not found</div>"))
		return
	}

	if build.LogFile == "" {
		w.Write([]byte("<div class=\"text-gray-400\">Log file not available yet...</div>"))
		return
	}

	logFile, err := os.Open(build.LogFile)
	if err != nil {
		w.Write([]byte("<div class=\"text-gray-400\">Failed to open log file</div>"))
		return
	}
	defer logFile.Close()

	logContent, err := io.ReadAll(logFile)
	if err != nil {
		w.Write([]byte("<div class=\"text-gray-400\">Failed to read log file</div>"))
		return
	}

	data := map[string]interface{}{
		"Log": template.HTML(strings.ReplaceAll(string(logContent), "\n", "<br>")),
	}

	h.renderPartial(w, "build_log.html", data)
}

func (h *Handler) PartialBuildStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	build, err := h.store.GetBuild(id)
	if err != nil {
		w.Write([]byte("<span>unknown</span>"))
		return
	}

	data := map[string]interface{}{
		"Status": build.Status,
	}

	h.renderPartial(w, "build_status.html", data)
}

func (h *Handler) render(w http.ResponseWriter, page string, data interface{}) {
	w.Header().Set("Content-Type", "text/html")

	tmpl, ok := h.pages[page]
	if !ok {
		http.Error(w, "template not found: "+page, http.StatusInternalServerError)
		return
	}

	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) renderPartial(w http.ResponseWriter, name string, data interface{}) {
	w.Header().Set("Content-Type", "text/html")

	if err := h.partials.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := src + "/" + entry.Name()
		dstPath := dst + "/" + entry.Name()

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

func formatBytes(bytes uint64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/TB)
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
