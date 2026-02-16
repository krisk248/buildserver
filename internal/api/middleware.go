package api

import (
	"net/http"

	"buildserver/internal/config"
)

func AuthMiddleware(cfg *config.ServerConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.Auth.Enabled {
				next.ServeHTTP(w, r)
				return
			}

			if r.URL.Path == "/api/health" {
				next.ServeHTTP(w, r)
				return
			}

			apiKey := r.Header.Get("X-API-Key")
			if apiKey == "" || apiKey != cfg.Auth.APIKey {
				respondJSON(w, http.StatusUnauthorized, Response{
					Error: "unauthorized",
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
