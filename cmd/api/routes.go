package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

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

// routes builds every handler and registers every route.
func routes(conn *sql.DB, jwtSecret []byte) *http.ServeMux {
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
	requireAuth := middleware.RequireAuth([]byte(jwtSecret))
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
	authHandler := handlers.NewAuthHandler(userStore, []byte(jwtSecret), 24*time.Hour)
	mux.HandleFunc("POST /auth/signup", authHandler.Signup)
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	// CART ENDPOINTS
	cartHandler := handlers.NewCartHandler(cartStore)
	mux.Handle("GET /cart", authOnly(cartHandler.List))
	mux.Handle("PUT /cart/items/{productId}", authOnly(cartHandler.SetQuantity))
	mux.Handle("DELETE /cart/items/{productId}", authOnly(cartHandler.Remove))

	// ORDER ENDPOINTS
	orderHandler := handlers.NewOrderHandler(orderStore)
	mux.Handle("POST /orders/checkout", authOnly(orderHandler.Checkout))
	mux.Handle("GET /orders", authOnly(orderHandler.List))
	mux.Handle("GET /orders/{id}", authOnly(orderHandler.Get))
	mux.Handle("POST /orders/{id}/pay", authOnly(orderHandler.Pay))
	mux.Handle("POST /orders/{id}/ship", adminOnly(orderHandler.Ship))
	mux.Handle("POST /orders/{id}/cancel", authOnly(orderHandler.Cancel))
	mux.Handle("POST /admin/orders/{id}/cancel", adminOnly(orderHandler.AdminCancel))

	return mux
}
