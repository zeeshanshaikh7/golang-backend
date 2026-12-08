package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zeeshanshaikh7/storefront/internal/auth"
)

func TestRequireAuth(t *testing.T) {
	secret := []byte("test-secret-that-is-at-least-32-chars-long")

	validToken, err := auth.IssueToken("user-1", "customer", secret, time.Hour)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}

	expiredToken, err := auth.IssueToken("user-1", "customer", secret, -time.Minute)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}

	otherSecretToken, err := auth.IssueToken("user-1", "customer", []byte("a-different-secret-also-32-chars-long"), time.Hour)
	if err != nil {
		t.Fatalf("failed to issue token: %v", err)
	}

	tests := []struct {
		name         string
		authHeader   string
		wantedStatus int
	}{
		{"no header", "", http.StatusUnauthorized},
		{"valid token", "Bearer " + validToken, http.StatusOK},
		{"wrong scheme", "Basic abc", http.StatusUnauthorized},
		{"garbage token", "Bearer garbage", http.StatusUnauthorized},
		{"expired token", "Bearer " + expiredToken, http.StatusUnauthorized},
		{"wrong secret", "Bearer " + otherSecretToken, http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})

			h := RequireAuth(secret)(next)

			req := httptest.NewRequest(http.MethodGet, "/", nil)

			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)

			if rr.Code != tt.wantedStatus {
				t.Errorf("got status %d, want %d", rr.Code, tt.wantedStatus)
			}
		})
	}
}
