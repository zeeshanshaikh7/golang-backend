package handlers

import (
	"errors"
	"log"
	"net/http"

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

func (h *OrderHandler) CheckoutOrder(w http.ResponseWriter, r *http.Request) {
	// claim from context
	claim, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	// 2. create order
	order, err := h.orders.Checkout(r.Context(), claim.Subject)

	if errors.Is(err, store.ErrCartEmpty) {
		writeError(w, http.StatusBadRequest, store.ErrCartEmpty.Error())
		return
	}

	if errors.Is(err, store.ErrOutOfStock) {
		writeError(w, http.StatusConflict, store.ErrOutOfStock.Error())
		return
	}

	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 3. save order
	writeJSON(w, http.StatusCreated, order)
}

func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	claim, ok := middleware.ClaimsFrom(r.Context())

	if !ok {
		writeError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	orders, err := h.orders.ListByUser(r.Context(), claim.Subject)

	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, orders)

}
