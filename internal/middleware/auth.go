package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/zeeshanshaikh7/storefront/internal/auth"
	"github.com/zeeshanshaikh7/storefront/internal/httpx"
)

type ctxKey struct{}

func RequireAuth(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 1. read the Authorization header
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || strings.TrimSpace(token) == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "missing or invalid token")

				return
			}

			// 2. parse the token and validate it
			claims, err := auth.ParseToken(token, secret)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "missing or invalid token")
				return
			}

			// 3. attach claims to the request context
			ctx := context.WithValue(r.Context(), ctxKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := ClaimsFrom(r.Context())
		if !ok || claims.Role != "admin" {
			httpx.WriteError(w, http.StatusForbidden, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ClaimsFrom(ctx context.Context) (*auth.Claims, bool) {
	c, ok := ctx.Value(ctxKey{}).(*auth.Claims)
	return c, ok
}
