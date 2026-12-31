// Package server assembles the gateway HTTP handler from configuration.
package server

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/satria/api-gateway/internal/config"
	"github.com/satria/api-gateway/internal/middleware"
	"github.com/satria/api-gateway/internal/proxy"
	"github.com/satria/api-gateway/internal/ratelimit"
	"github.com/satria/api-gateway/internal/respond"
)

// New builds the root gateway handler. Proxied requests flow through
// request ID → logging → rate limit → auth → routing; /healthz is served
// directly without rate limiting or auth so that probes stay cheap.
func New(cfg *config.Config, logger *slog.Logger) (http.Handler, error) {
	router, err := proxy.New(cfg.Routes)
	if err != nil {
		return nil, fmt.Errorf("build router: %w", err)
	}

	var h http.Handler = router
	h = middleware.Auth(cfg.APIKeys, router, h)
	if cfg.RateLimit.RPS > 0 {
		limiter, err := ratelimit.NewLimiter(cfg.RateLimit.RPS, cfg.RateLimit.Burst)
		if err != nil {
			return nil, fmt.Errorf("build rate limiter: %w", err)
		}
		h = middleware.RateLimit(limiter, h)
	}
	h = middleware.Logging(logger, h)
	h = middleware.RequestID(h)

	health := middleware.RequestID(middleware.Logging(logger, http.HandlerFunc(healthHandler)))

	mux := http.NewServeMux()
	mux.Handle("/healthz", health)
	mux.Handle("/", h)
	return mux, nil
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	respond.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
