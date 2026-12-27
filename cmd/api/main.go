package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/zeeshanshaikh7/storefront/internal/config"
	"github.com/zeeshanshaikh7/storefront/internal/db"
	"github.com/zeeshanshaikh7/storefront/internal/middleware"
	"github.com/zeeshanshaikh7/storefront/internal/store"
	"github.com/zeeshanshaikh7/storefront/internal/worker"
)

func newLogger(env string) *slog.Logger {
	if env == "production" {
		return slog.New(middleware.ContextHandler{
			Handler: slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
				Level: slog.LevelInfo,
			}),
		})
	}
	return slog.New(middleware.ContextHandler{
		Handler: slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}),
	})
}

func main() {
	if err := run(); err != nil {
		slog.Error("startup failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	logger := newLogger(cfg.Env)
	slog.SetDefault(logger)

	conn, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer conn.Close()
	slog.Info("database connected")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	defer stop()

	expirer := worker.NewOrderExpirer(store.NewOrderStore(conn), 30*time.Minute, time.Minute)
	workerCtx, stopWorker := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { expirer.Run(workerCtx) })
	defer func() {
		stopWorker() // tell the worker to stop
		wg.Wait()    // and wait until it actually has
	}()

	mux := routes(conn, []byte(cfg.JWTSecret))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           middleware.Request(middleware.LogRequest(logger)(mux)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)

	go func() {
		slog.Info("server starting", "addr", srv.Addr, "env", cfg.Env)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh: // server failed to start
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done(): // Ctrl+C
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)

}
