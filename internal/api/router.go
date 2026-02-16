package api

import (
	"net/http"
	"time"

	"buildserver/internal/config"
	"buildserver/internal/queue"
	"buildserver/internal/store"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func NewRouter(q *queue.Queue, s *store.Store, projects map[string]*config.ProjectGroup, cfg *config.ServerConfig) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))

	handler := NewHandler(q, s, projects, cfg)

	r.Use(AuthMiddleware(cfg))

	r.Get("/health", handler.Health)
	r.Get("/stats", handler.Stats)

	r.Get("/projects", handler.ListProjects)
	r.Get("/projects/{name}", handler.GetProject)
	r.Post("/projects/{name}/build", handler.TriggerBuild)

	r.Post("/groups/{group}/build", handler.TriggerGroupBuild)

	r.Get("/builds", handler.ListBuilds)
	r.Get("/builds/{id}", handler.GetBuild)
	r.Get("/builds/{id}/logs", handler.GetBuildLogs)
	r.Post("/builds/{id}/cancel", handler.CancelBuild)
	r.Post("/builds/{id}/rollback", handler.RollbackBuild)

	r.Get("/config", handler.GetConfig)

	return r
}
