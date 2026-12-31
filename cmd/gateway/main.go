// Command gateway runs the API gateway: a YAML-configured reverse proxy
// with API key auth and per-client rate limiting.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/satria/api-gateway/internal/config"
	"github.com/satria/api-gateway/internal/server"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to the YAML configuration file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(*configPath)
	if err != nil {
		fatal(logger, err)
	}
	handler, err := server.New(cfg, logger)
	if err != nil {
		fatal(logger, err)
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("gateway listening", slog.String("addr", cfg.Listen))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		fatal(logger, err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			fatal(logger, fmt.Errorf("shutdown: %w", err))
		}
		logger.Info("gateway stopped")
	}
}

func fatal(logger *slog.Logger, err error) {
	if !errors.Is(err, http.ErrServerClosed) {
		logger.Error("gateway fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
