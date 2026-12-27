package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/zeeshanshaikh7/storefront/internal/store"
)

// TestMain runs once before all tests in this package. The handlers log every
// 500 they return; the error cases below trigger those on purpose, so the logs
// are discarded to keep the test output readable.
func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

// fakeProductStore stands in for store.ProductStore in handler tests.
// Each test sets the values a method should return, and afterwards checks
// what the handler called and passed in. No database is involved.
type fakeProductStore struct {
	// What the methods return.
	product   *store.Product  // GetByID
	products  []store.Product // List
	count     int             // Count
	createErr error
	getErr    error
	listErr   error
	countErr  error
	updateErr error
	deleteErr error

	// What the handler did.
	calls     []string       // method names, in call order
	gotID     string         // id given to GetByID or Delete
	gotLimit  int            // limit given to List
	gotOffset int            // offset given to List
	saved     *store.Product // copy of the product given to Create or Update
}

func (f *fakeProductStore) Create(_ context.Context, p *store.Product) error {
	f.calls = append(f.calls, "Create")
	saved := *p
	f.saved = &saved
	if f.createErr != nil {
		return f.createErr
	}
	p.ID = "22222222-2222-2222-2222-222222222222" // what the database would generate
	p.IsActive = true
	return nil
}

func (f *fakeProductStore) GetByID(_ context.Context, id string) (*store.Product, error) {
	f.calls = append(f.calls, "GetByID")
	f.gotID = id
	if f.getErr != nil {
		return nil, f.getErr
	}
	p := *f.product // a copy, so a handler changing it can't change the test data
	return &p, nil
}

func (f *fakeProductStore) List(_ context.Context, limit, offset int) ([]store.Product, error) {
	f.calls = append(f.calls, "List")
	f.gotLimit, f.gotOffset = limit, offset
	return f.products, f.listErr
}

func (f *fakeProductStore) Count(_ context.Context) (int, error) {
	f.calls = append(f.calls, "Count")
	return f.count, f.countErr
}

func (f *fakeProductStore) Update(_ context.Context, p *store.Product) error {
	f.calls = append(f.calls, "Update")
	saved := *p
	f.saved = &saved
	return f.updateErr
}

func (f *fakeProductStore) Delete(_ context.Context, id string) error {
	f.calls = append(f.calls, "Delete")
	f.gotID = id
	return f.deleteErr
}

// productCase is one row in a table test.
type productCase struct {
	name       string
	method     string
	path       string
	body       string
	fake       *fakeProductStore
	wantStatus int
	wantBody   string // text the response body must contain ("" = don't check)
	wantCalls  string // store methods called, comma-separated ("" = none)

	// check, if set, runs extra assertions after the request.
	check func(t *testing.T, f *fakeProductStore, rec *httptest.ResponseRecorder)
}

const (
	testProductID = "11111111-1111-1111-1111-111111111111"
	errDB         = "connection refused" // stands in for any unexpected store error
)

// existingLamp returns a product as GetByID would load it.
func existingLamp() *store.Product {
	return &store.Product{ID: testProductID, Name: "Lamp", Description: "Desk lamp", Price: 4000, Stock: 5, IsActive: true}
}

// runProductCases sends each case's request through a mux with the real
// routes (so r.PathValue works) and checks status, body and store calls.
// Auth middleware is left out on purpose: it has its own tests.
func runProductCases(t *testing.T, cases []productCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewProductHandler(tc.fake)
			mux := http.NewServeMux()
			mux.HandleFunc("POST /products", h.Create)
			mux.HandleFunc("GET /products", h.List)
			mux.HandleFunc("GET /products/{id}", h.Get)
			mux.HandleFunc("PATCH /products/{id}", h.Update)
			mux.HandleFunc("DELETE /products/{id}", h.Delete)

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tc.wantBody)
			}
			if got := strings.Join(tc.fake.calls, ","); got != tc.wantCalls {
				t.Errorf("store calls = %q, want %q", got, tc.wantCalls)
			}
			if tc.check != nil {
				tc.check(t, tc.fake, rec)
			}
		})
	}
}

func TestProductHandler_Create(t *testing.T) {
	runProductCases(t, []productCase{
		{
			name: "valid product", method: "POST", path: "/products",
			body:       `{"name":"  Lamp  ","description":"Desk lamp","price":4000,"stock":5}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusCreated, wantBody: `"id":"22222222-2222-2222-2222-222222222222"`, wantCalls: "Create",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if f.saved.Name != "Lamp" {
					t.Errorf("saved name = %q, want %q (trimmed)", f.saved.Name, "Lamp")
				}
			},
		},
		{
			name: "client cannot set id or is_active", method: "POST", path: "/products",
			body:       `{"name":"Lamp","description":"x","price":100,"id":"hacked","is_active":false}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusCreated, wantCalls: "Create",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if f.saved.ID != "" || f.saved.IsActive {
					t.Errorf("client-sent fields reached the store: id=%q is_active=%v", f.saved.ID, f.saved.IsActive)
				}
			},
		},
		{
			name: "broken JSON", method: "POST", path: "/products", body: `{"name":`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "invalid JSON body", wantCalls: "",
		},
		{
			name: "empty body", method: "POST", path: "/products", body: ``,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "invalid JSON body", wantCalls: "",
		},
		{
			name: "missing name", method: "POST", path: "/products",
			body:       `{"description":"x","price":100}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "name is required", wantCalls: "",
		},
		{
			name: "blank name", method: "POST", path: "/products",
			body:       `{"name":"   ","description":"x","price":100}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "name is required", wantCalls: "",
		},
		{
			name: "missing description", method: "POST", path: "/products",
			body:       `{"name":"Lamp","price":100}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "description is required", wantCalls: "",
		},
		{
			name: "zero price", method: "POST", path: "/products",
			body:       `{"name":"Lamp","description":"x","price":0}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "price must be greater than 0", wantCalls: "",
		},
		{
			name: "negative stock", method: "POST", path: "/products",
			body:       `{"name":"Lamp","description":"x","price":100,"stock":-1}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "stock cannot be negative", wantCalls: "",
		},
		{
			name: "store fails", method: "POST", path: "/products",
			body:       `{"name":"Lamp","description":"x","price":100}`,
			fake:       &fakeProductStore{createErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "Create",
			check: func(t *testing.T, _ *fakeProductStore, rec *httptest.ResponseRecorder) {
				if strings.Contains(rec.Body.String(), errDB) {
					t.Errorf("internal error leaked to the client: %s", rec.Body.String())
				}
			},
		},
	})
}

func TestProductHandler_Get(t *testing.T) {
	runProductCases(t, []productCase{
		{
			name: "found", method: "GET", path: "/products/" + testProductID,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusOK, wantBody: `"name":"Lamp"`, wantCalls: "GetByID",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if f.gotID != testProductID {
					t.Errorf("store got id %q, want %q", f.gotID, testProductID)
				}
			},
		},
		{
			name: "invalid id", method: "GET", path: "/products/abc",
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "invalid product id", wantCalls: "",
		},
		{
			name: "not found", method: "GET", path: "/products/" + testProductID,
			fake:       &fakeProductStore{getErr: store.ErrNotFound},
			wantStatus: http.StatusNotFound, wantBody: "product not found", wantCalls: "GetByID",
		},
		{
			name: "store fails", method: "GET", path: "/products/" + testProductID,
			fake:       &fakeProductStore{getErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "GetByID",
		},
	})
}

func TestProductHandler_List(t *testing.T) {
	twoProducts := []store.Product{{Name: "Lamp"}, {Name: "Mug"}}

	runProductCases(t, []productCase{
		{
			name: "defaults", method: "GET", path: "/products",
			fake:       &fakeProductStore{products: twoProducts, count: 42},
			wantStatus: http.StatusOK, wantBody: `"limit":20,"offset":0,"total":42`, wantCalls: "List,Count",
			check: func(t *testing.T, f *fakeProductStore, rec *httptest.ResponseRecorder) {
				if f.gotLimit != 20 || f.gotOffset != 0 {
					t.Errorf("store got limit=%d offset=%d, want 20 and 0", f.gotLimit, f.gotOffset)
				}
				if !strings.Contains(rec.Body.String(), `"name":"Mug"`) {
					t.Errorf("items missing from body: %s", rec.Body.String())
				}
			},
		},
		{
			name: "limit and offset are passed to the store", method: "GET", path: "/products?limit=5&offset=10",
			fake:       &fakeProductStore{products: twoProducts, count: 42},
			wantStatus: http.StatusOK, wantBody: `"limit":5,"offset":10`, wantCalls: "List,Count",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if f.gotLimit != 5 || f.gotOffset != 10 {
					t.Errorf("store got limit=%d offset=%d, want 5 and 10", f.gotLimit, f.gotOffset)
				}
			},
		},
		{
			name: "empty page", method: "GET", path: "/products?offset=100",
			fake:       &fakeProductStore{products: []store.Product{}, count: 2},
			wantStatus: http.StatusOK, wantBody: `"items":[]`, wantCalls: "List,Count",
		},
		{
			name: "limit not a number", method: "GET", path: "/products?limit=abc",
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "limit must be between 1 and 100", wantCalls: "",
		},
		{
			name: "limit too large", method: "GET", path: "/products?limit=500",
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "limit must be between 1 and 100", wantCalls: "",
		},
		{
			name: "negative offset", method: "GET", path: "/products?offset=-1",
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "offset must be 0 or more", wantCalls: "",
		},
		{
			name: "list fails", method: "GET", path: "/products",
			fake:       &fakeProductStore{listErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "List",
		},
		{
			name: "count fails", method: "GET", path: "/products",
			fake:       &fakeProductStore{products: twoProducts, countErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "List,Count",
		},
	})
}

func TestProductHandler_Update(t *testing.T) {
	path := "/products/" + testProductID

	runProductCases(t, []productCase{
		{
			name: "change only the price", method: "PATCH", path: path, body: `{"price":2500}`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusOK, wantBody: `"price":2500`, wantCalls: "GetByID,Update",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				want := existingLamp()
				want.Price = 2500
				if *f.saved != *want {
					t.Errorf("saved %+v, want %+v (only price changed)", *f.saved, *want)
				}
			},
		},
		{
			name: "stock can be set to zero", method: "PATCH", path: path, body: `{"stock":0}`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusOK, wantCalls: "GetByID,Update",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if f.saved.Stock != 0 {
					t.Errorf("saved stock = %d, want 0", f.saved.Stock)
				}
			},
		},
		{
			name: "empty body changes nothing", method: "PATCH", path: path, body: `{}`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusOK, wantCalls: "GetByID,Update",
			check: func(t *testing.T, f *fakeProductStore, _ *httptest.ResponseRecorder) {
				if *f.saved != *existingLamp() {
					t.Errorf("saved %+v, want it unchanged", *f.saved)
				}
			},
		},
		{
			name: "invalid id", method: "PATCH", path: "/products/abc", body: `{"price":1}`,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "invalid product id", wantCalls: "",
		},
		{
			name: "broken JSON", method: "PATCH", path: path, body: `{"price":`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusBadRequest, wantBody: "invalid JSON body", wantCalls: "",
		},
		{
			name: "blank name is rejected", method: "PATCH", path: path, body: `{"name":"  "}`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusBadRequest, wantBody: "name is required", wantCalls: "GetByID",
		},
		{
			name: "negative price is rejected", method: "PATCH", path: path, body: `{"price":-5}`,
			fake:       &fakeProductStore{product: existingLamp()},
			wantStatus: http.StatusBadRequest, wantBody: "price must be greater than 0", wantCalls: "GetByID",
		},
		{
			name: "not found", method: "PATCH", path: path, body: `{"price":1}`,
			fake:       &fakeProductStore{getErr: store.ErrNotFound},
			wantStatus: http.StatusNotFound, wantBody: "product not found", wantCalls: "GetByID",
		},
		{
			name: "loading fails", method: "PATCH", path: path, body: `{"price":1}`,
			fake:       &fakeProductStore{getErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "GetByID",
		},
		{
			name: "deleted between load and save", method: "PATCH", path: path, body: `{"price":1}`,
			fake:       &fakeProductStore{product: existingLamp(), updateErr: store.ErrNotFound},
			wantStatus: http.StatusNotFound, wantBody: "product not found", wantCalls: "GetByID,Update",
		},
		{
			name: "saving fails", method: "PATCH", path: path, body: `{"price":1}`,
			fake:       &fakeProductStore{product: existingLamp(), updateErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "GetByID,Update",
		},
	})
}

func TestProductHandler_Delete(t *testing.T) {
	path := "/products/" + testProductID

	runProductCases(t, []productCase{
		{
			name: "deleted", method: "DELETE", path: path,
			fake:       &fakeProductStore{},
			wantStatus: http.StatusNoContent, wantCalls: "Delete",
			check: func(t *testing.T, f *fakeProductStore, rec *httptest.ResponseRecorder) {
				if rec.Body.Len() != 0 {
					t.Errorf("204 must have no body, got %q", rec.Body.String())
				}
				if f.gotID != testProductID {
					t.Errorf("store got id %q, want %q", f.gotID, testProductID)
				}
			},
		},
		{
			name: "invalid id", method: "DELETE", path: "/products/abc",
			fake:       &fakeProductStore{},
			wantStatus: http.StatusBadRequest, wantBody: "invalid product id", wantCalls: "",
		},
		{
			name: "not found", method: "DELETE", path: path,
			fake:       &fakeProductStore{deleteErr: store.ErrNotFound},
			wantStatus: http.StatusNotFound, wantBody: "product not found", wantCalls: "Delete",
		},
		{
			name: "store fails", method: "DELETE", path: path,
			fake:       &fakeProductStore{deleteErr: errors.New(errDB)},
			wantStatus: http.StatusInternalServerError, wantBody: "internal error", wantCalls: "Delete",
		},
	})
}
