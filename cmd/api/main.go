package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zeeshanshaikh7/storefront/internal/config"
	"github.com/zeeshanshaikh7/storefront/internal/db"
	"github.com/zeeshanshaikh7/storefront/internal/docs"
	"github.com/zeeshanshaikh7/storefront/internal/handlers"
	"github.com/zeeshanshaikh7/storefront/internal/middleware"
	"github.com/zeeshanshaikh7/storefront/internal/store"
)

func healthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func readyz(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := conn.PingContext(ctx); err != nil {
			slog.ErrorContext(r.Context(), "readyz: db ping failed", "err", err)
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("OK"))
	}
}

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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", readyz(conn))

	// API DOCS: Swagger UI at /docs
	docs.Register(mux)

	// STORES
	productStore := store.NewProductStore(conn)
	userStore := store.NewUserStore(conn)
	cartStore := store.NewCartStore(conn)
	orderStore := store.NewOrderStore(conn)

	// MIDDLEWARE
	requireAuth := middleware.RequireAuth([]byte(cfg.JWTSecret))
	adminOnly := func(h http.HandlerFunc) http.Handler {
		return requireAuth(middleware.RequireAdmin(h))
	}
	authOnly := func(h http.HandlerFunc) http.Handler {
		return requireAuth(h)
	}

	// PRODUCT ENDPOINTS
	productHandler := handlers.NewProductHandler(productStore)
	mux.Handle("POST /products", adminOnly(productHandler.Create))
	mux.HandleFunc("GET /products/{id}", productHandler.Get)
	mux.HandleFunc("GET /products", productHandler.List)
	mux.Handle("PATCH /products/{id}", adminOnly(productHandler.Update))
	mux.Handle("DELETE /products/{id}", adminOnly(productHandler.Delete))

	// AUTH ENDPOINTS
	authHandler := handlers.NewAuthHandler(userStore, []byte(cfg.JWTSecret), 24*time.Hour)
	mux.HandleFunc("POST /auth/signup", authHandler.Signup)
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	// CART ENDPOINTS
	cartHandler := handlers.NewCartHandler(cartStore)
	mux.Handle("GET /cart", authOnly(cartHandler.List))
	mux.Handle("PUT /cart/items/{productId}", authOnly(cartHandler.SetQuantity))
	mux.Handle("DELETE /cart/items/{productId}", authOnly(cartHandler.Delete))

	// ORDER ENDPOINTS
	orderHandler := handlers.NewOrderHandler(orderStore)
	mux.Handle("POST /orders/checkout", authOnly(orderHandler.CheckoutOrder))
	mux.Handle("GET /orders", authOnly(orderHandler.List))
	mux.Handle("GET /orders/{id}", authOnly(orderHandler.Get))
	mux.Handle("POST /orders/{id}/pay", authOnly(orderHandler.Pay))
	mux.Handle("POST /orders/{id}/ship", adminOnly(orderHandler.Ship))
	mux.Handle("POST /orders/{id}/cancel", authOnly(orderHandler.Cancel))
	mux.Handle("POST /admin/orders/{id}/cancel", adminOnly(orderHandler.AdminCancel))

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
