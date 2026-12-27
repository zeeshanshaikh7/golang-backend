package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/zeeshanshaikh7/storefront/internal/store"
)

type productPage struct {
	Items  []store.Product `json:"items"`
	Limit  int             `json:"limit"`
	Offset int             `json:"offset"`
	Total  int             `json:"total"`
}

type createProductRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	Stock       int    `json:"stock"`
}

type updateProductRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Price       *int64  `json:"price"`
	Stock       *int    `json:"stock"`
}

func (req createProductRequest) Validate() error {
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(req.Description) == "" {
		return errors.New("description is required")
	}
	if req.Price <= 0 {
		return errors.New("price must be greater than 0")
	}
	if req.Stock < 0 {
		return errors.New("stock cannot be negative")
	}
	return nil
}

type ProductHandler struct {
	store *store.ProductStore
}

func NewProductHandler(store *store.ProductStore) *ProductHandler {
	return &ProductHandler{store: store}
}

func (h *ProductHandler) Create(w http.ResponseWriter, r *http.Request) {
	// 1. Decode the JSON body. Limit it to 1 MB so nobody can send a huge body.
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req createProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	// 2. Validate.
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 3. Copy only the allowed fields into a store.Product.
	p := store.Product{
		Name:        strings.TrimSpace(req.Name),
		Description: req.Description,
		Price:       req.Price,
		Stock:       req.Stock,
	}

	// 4. Save it. Create fills in p.ID, p.IsActive and the timestamps.
	if err := h.store.Create(r.Context(), &p); err != nil {
		slog.ErrorContext(r.Context(), "create product failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error") // ...not to the client
		return
	}

	// 5. Respond 201 Created with the full product.
	writeJSON(w, http.StatusCreated, p)
}

func (h *ProductHandler) Get(w http.ResponseWriter, r *http.Request) {
	// 1. read the id from the URL
	id := r.PathValue("id")

	// 2. not a valid UUID?        → 400
	_, err := uuid.Parse(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid Product id")
		return
	}

	// 3. load it from the store
	//      store.ErrNotFound      → 404
	//      any other error        → log + 500
	p, err := h.store.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		slog.ErrorContext(r.Context(), "get product failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 4. success                  → 200 + product JSON
	writeJSON(w, http.StatusOK, p)
}

func (h *ProductHandler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)

	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	products, err := h.store.List(r.Context(), limit, offset)

	if err != nil {
		slog.ErrorContext(r.Context(), "list product failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	total, err := h.store.Count(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "count products failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, productPage{
		Items:  products,
		Limit:  limit,
		Offset: offset,
		Total:  total,
	})
}

func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	// 1. id from URL, uuid.Parse            → 400          (copy from Get)
	id := r.PathValue("id")
	_, err := uuid.Parse(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid product id")
		return
	}

	// 2. MaxBytesReader + decode body       → 400          (copy from Create, but updateProductRequest)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req updateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	// 3. p, err := h.store.GetByID(...)     → 404 / 500    (copy from Get)
	p, err := h.store.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		slog.ErrorContext(r.Context(), "load product for update failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// 4. apply the fields that were sent                   (new, below)
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		p.Description = *req.Description
	}
	if req.Price != nil {
		p.Price = *req.Price
	}
	if req.Stock != nil {
		p.Stock = *req.Stock
	}

	// 5. validate the result                → 400          (new, below)
	check := createProductRequest{
		Name:        p.Name,
		Description: p.Description,
		Price:       p.Price,
		Stock:       p.Stock,
	}
	if err := check.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 6. h.store.Update(r.Context(), p)     → 404 / 500
	if err := h.store.Update(r.Context(), p); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		slog.ErrorContext(r.Context(), "update product failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// 7. writeJSON(w, http.StatusOK, p)
	writeJSON(w, http.StatusOK, p)
}

func (h *ProductHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// 1. id from URL, uuid.Parse        → 400
	id := r.PathValue("id")

	_, err := uuid.Parse(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid product id")
		return
	}

	// 2. h.store.Delete(r.Context(), id)
	err = h.store.Delete(r.Context(), id)
	if err != nil {
		//      store.ErrNotFound           → 404
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		//      other error                 → log + 500
		slog.ErrorContext(r.Context(), "delete product failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// 3. w.WriteHeader(http.StatusNoContent)   ← 204, no body, no writeJSON
	w.WriteHeader(http.StatusNoContent)
}
