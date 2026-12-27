package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/zeeshanshaikh7/storefront/internal/middleware"
	"github.com/zeeshanshaikh7/storefront/internal/store"
)

type CartHandler struct {
	cartStore *store.CartStore
}

type cartResponse struct {
	Items []store.CartItem `json:"items"`
	Total int64            `json:"total"`
}

func NewCartHandler(cartStore *store.CartStore) *CartHandler {
	return &CartHandler{cartStore: cartStore}
}

func (h *CartHandler) List(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	userID := claims.Subject

	items, err := h.cartStore.List(r.Context(), userID)

	if err != nil {
		slog.ErrorContext(r.Context(), "list cart failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	var total int64
	for _, item := range items {
		total += item.Price * int64(item.Quantity)
	}

	writeJSON(w, http.StatusOK, cartResponse{
		Items: items,
		Total: total,
	})
}

func (h *CartHandler) SetQuantity(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	productID := r.PathValue("productId")

	if _, err := uuid.Parse(productID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid product id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Quantity int `json:"quantity"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if req.Quantity < 1 {
		writeError(w, http.StatusBadRequest, "quantity must be at least 1")
		return
	}

	err := h.cartStore.SetQuantity(r.Context(), claims.Subject, productID, req.Quantity)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product not found")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "set cart quantity failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.WriteHeader(http.StatusNoContent)

}

func (h *CartHandler) Remove(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	productID := r.PathValue("productId")

	if _, err := uuid.Parse(productID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid product id")
		return
	}

	err := h.cartStore.Remove(r.Context(), claims.Subject, productID)

	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "item not in cart")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "remove cart item failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
