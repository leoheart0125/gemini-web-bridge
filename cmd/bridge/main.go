package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kenneth/gemini-web-bridge/internal/config"
	"github.com/kenneth/gemini-web-bridge/internal/hub"
	"github.com/kenneth/gemini-web-bridge/internal/mcpserver"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	h := hub.New(hub.Options{
		Token:          cfg.Token,
		OriginPatterns: cfg.AllowedOriginPatterns(),
		Logger:         logger,
	})
	defer h.Close()

	startedAt := time.Now()
	mux := newRouter(h, logger, startedAt)

	// Do NOT set http.Server.WriteTimeout so long-running MCP SSE streams and WebSockets are never severed.
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("gemini-web-bridge listening",
			"addr", cfg.Addr,
			"token_file", cfg.TokenFile,
			"allowed_origins", cfg.AllowedOriginPatterns(),
		)
		errCh <- srv.ListenAndServe()
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case <-sigCtx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server exited unexpectedly", "error", err)
			os.Exit(1)
		}
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	h.Close()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("gemini-web-bridge stopped")
}

func newRouter(h *hub.Hub, logger *slog.Logger, startedAt time.Time) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpserver.NewHTTPHandler(h, logger))
	mux.HandleFunc("/ws", h.ServeWS)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		connected, lockState, _, _ := h.Snapshot()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":              "ok",
			"extension_connected": connected,
			"lock_state":          lockState,
			"uptime_sec":          int64(time.Since(startedAt).Seconds()),
		})
	})
	return mux
}
