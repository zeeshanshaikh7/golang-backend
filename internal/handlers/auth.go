package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/zeeshanshaikh7/storefront/internal/auth"
	"github.com/zeeshanshaikh7/storefront/internal/httpx"
	"github.com/zeeshanshaikh7/storefront/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	users     *store.UserStore
	jwtSecret []byte
	tokenTTL  time.Duration
}

func NewAuthHandler(store *store.UserStore, jwtSecret []byte, tokenTTL time.Duration) *AuthHandler {
	return &AuthHandler{
		users:     store,
		jwtSecret: jwtSecret,
		tokenTTL:  tokenTTL,
	}
}

type signupRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (req signupRequest) validate() error {
	addr, err := mail.ParseAddress(req.Email)
	if err != nil || addr.Address != req.Email {
		return errors.New("invalid email")
	}
	if len(req.Password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(req.Password) > 72 {
		return errors.New("password must be at most 72 characters")
	}
	if req.FirstName == "" {
		return errors.New("first name is required")
	}
	if req.LastName == "" {
		return errors.New("last name is required")
	}
	return nil
}

func (req loginRequest) validate() error {
	if req.Email == "" || req.Password == "" {
		return errors.New("email and password are required")
	}
	return nil
}

func (h *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	// 1. MaxBytesReader + decode signupRequest          → 400
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req signupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	// 2. normalize email, Validate()                    → 400
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)

	if err := req.validate(); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 3. hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	//      err → log + 500
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		slog.ErrorContext(r.Context(), "hash password failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 4. u := store.User{Email: ..., PasswordHash: string(hash), FirstName: ..., LastName: ...}
	u := store.User{
		Email:        req.Email,
		PasswordHash: string(hash),
		FirstName:    req.FirstName,
		LastName:     req.LastName,
	}

	// 5. h.users.Create(r.Context(), &u)
	//      store.ErrEmailTaken → 409 "email already registered"
	//      other error         → log + 500
	if err := h.users.Create(r.Context(), &u); err != nil {
		if errors.Is(err, store.ErrEmailTaken) {
			httpx.WriteError(w, http.StatusConflict, store.ErrEmailTaken.Error())
			return
		}
		slog.ErrorContext(r.Context(), "create user failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 6. httpx.WriteJSON(w, http.StatusCreated, u)            (the hash is hidden by json:"-")
	httpx.WriteJSON(w, http.StatusCreated, u)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if err := req.validate(); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	u, err := h.users.GetByEmail(r.Context(), req.Email)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "load user failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password))
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	if !u.IsActive {
		httpx.WriteError(w, http.StatusForbidden, "account is disabled")
		return
	}

	token, err := auth.IssueToken(u.ID, u.Role, h.jwtSecret, h.tokenTTL)
	if err != nil {
		slog.ErrorContext(r.Context(), "issue token failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  u,
	})
}
