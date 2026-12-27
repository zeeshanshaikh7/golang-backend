package handlers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/zeeshanshaikh7/storefront/internal/httpx"
	"github.com/zeeshanshaikh7/storefront/internal/middleware"
	"github.com/zeeshanshaikh7/storefront/internal/store"
)

type OrderHandler struct {
	orders *store.OrderStore
}

func NewOrderHandler(orders *store.OrderStore) *OrderHandler {
	return &OrderHandler{
		orders: orders,
	}
}

func (h *OrderHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	// claim from context
	claim, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	// 2. create order
	order, err := h.orders.Checkout(r.Context(), claim.Subject)

	if errors.Is(err, store.ErrCartEmpty) {
		httpx.WriteError(w, http.StatusBadRequest, store.ErrCartEmpty.Error())
		return
	}

	if errors.Is(err, store.ErrOutOfStock) {
		httpx.WriteError(w, http.StatusConflict, store.ErrOutOfStock.Error())
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "checkout failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 3. save order
	httpx.WriteJSON(w, http.StatusCreated, order)
}

func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	claim, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	orders, err := h.orders.ListByUser(r.Context(), claim.Subject)
	if err != nil {
		slog.ErrorContext(r.Context(), "list orders failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, orders)
}

func (h *OrderHandler) Get(w http.ResponseWriter, r *http.Request) {
	claim, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, ok := httpx.PathUUID(w, r, "id", "order")
	if !ok {
		return
	}

	order, err := h.orders.GetByID(r.Context(), id, claim.Subject)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "order not found")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "get order failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, order)

}

func (h *OrderHandler) Pay(w http.ResponseWriter, r *http.Request) {
	claim, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, ok := httpx.PathUUID(w, r, "id", "order")
	if !ok {
		return
	}

	order, err := h.orders.Pay(r.Context(), id, claim.Subject)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "order not found")
		return
	}

	if errors.Is(err, store.ErrNotPending) {
		httpx.WriteError(w, http.StatusConflict, "order not pending")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "pay order failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, order)

}

func (h *OrderHandler) Ship(w http.ResponseWriter, r *http.Request) {

	id, ok := httpx.PathUUID(w, r, "id", "order")
	if !ok {
		return
	}

	order, err := h.orders.Ship(r.Context(), id)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "order not found")
		return
	}

	if errors.Is(err, store.ErrNotPaid) {
		httpx.WriteError(w, http.StatusConflict, "order is not paid")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "ship order failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, order)

}

func (h *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	claim, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, ok := httpx.PathUUID(w, r, "id", "order")
	if !ok {
		return
	}

	order, err := h.orders.CancelByCustomer(r.Context(), id, claim.Subject)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "order not found")
		return
	}

	if errors.Is(err, store.ErrCannotCancel) {
		httpx.WriteError(w, http.StatusConflict, "order cannot cancelled")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "cancel order failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, order)

}

func (h *OrderHandler) AdminCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathUUID(w, r, "id", "order")
	if !ok {
		return
	}

	order, err := h.orders.CancelByAdmin(r.Context(), id)

	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "order not found")
		return
	}

	if errors.Is(err, store.ErrCannotCancel) {
		httpx.WriteError(w, http.StatusConflict, "order cannot be cancelled")
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "admin cancel order failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, order)
}
