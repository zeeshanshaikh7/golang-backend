package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// seedUser creates a customer and returns it.
func seedUser(t *testing.T, s *UserStore, email string) *User {
	t.Helper()
	u := &User{Email: email, PasswordHash: "x"}
	if err := s.Create(context.Background(), u); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return u
}

// seedProduct creates an active product and returns it.
func seedProduct(t *testing.T, s *ProductStore, price int64, stock int) *Product {
	t.Helper()
	p := &Product{Name: "Test product", Description: "x", Price: price, Stock: stock}
	if err := s.Create(context.Background(), p); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	return p
}

func TestCheckout_Success(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	users, products := NewUserStore(conn), NewProductStore(conn)
	cart, orders := NewCartStore(conn), NewOrderStore(conn)

	// arrange: a user with 2 mugs and 1 lamp in the cart
	u := seedUser(t, users, "alice@example.com")
	mug := seedProduct(t, products, 1500, 5)
	lamp := seedProduct(t, products, 4000, 2)
	cart.SetQuantity(ctx, u.ID, mug.ID, 2)
	cart.SetQuantity(ctx, u.ID, lamp.ID, 1)

	// act
	order, err := orders.Checkout(ctx, u.ID)

	// assert
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if order.Total != 7000 {
		t.Errorf("total = %d, want 7000", order.Total)
	}
	if order.Status != "pending" {
		t.Errorf("status = %q, want pending", order.Status)
	}

	gotMug, _ := products.GetByID(ctx, mug.ID)
	if gotMug.Stock != 3 {
		t.Errorf("mug stock = %d, want 3", gotMug.Stock)
	}

	items, _ := cart.List(ctx, u.ID)
	if len(items) != 0 {
		t.Errorf("cart has %d items after checkout, want 0", len(items))
	}
}

func TestCheckout_EmptyCart(t *testing.T) {
	// arrange: a user with nothing in the cart
	conn := newTestDB(t)
	ctx := context.Background()
	u := seedUser(t, NewUserStore(conn), "alice@example.com")

	// act
	_, err := NewOrderStore(conn).Checkout(ctx, u.ID)

	// assert
	if !errors.Is(err, ErrCartEmpty) {
		t.Fatalf("err = %v, want ErrCartEmpty", err)
	}
}

func TestCheckout_OutOfStock(t *testing.T) {
	// ── ARRANGE ──────────────────────────────────────────────
	conn := newTestDB(t)
	ctx := context.Background()
	products, cart := NewProductStore(conn), NewCartStore(conn)
	u := seedUser(t, NewUserStore(conn), "alice@example.com")
	p := seedProduct(t, products, 1500, 2) // only 2 in stock

	if err := cart.SetQuantity(ctx, u.ID, p.ID, 5); err != nil {
		t.Fatalf("setup: add to cart: %v", err)
	}

	// ── ACT ──────────────────────────────────────────────────
	_, err := NewOrderStore(conn).Checkout(ctx, u.ID)

	// ── ASSERT ───────────────────────────────────────────────
	if !errors.Is(err, ErrOutOfStock) {
		t.Fatalf("err = %v, want ErrOutOfStock", err)
	}

	got, err := products.GetByID(ctx, p.ID)
	if err != nil {
		t.Fatalf("reload product: %v", err)
	}
	if got.Stock != 2 {
		t.Errorf("stock = %d, want 2 (rollback should have kept it)", got.Stock)
	}

	items, err := cart.List(ctx, u.ID)
	if err != nil {
		t.Fatalf("reload cart: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("cart has %d items, want 1 (cart should be kept)", len(items))
	}
}

func TestCheckout_LastItemRace(t *testing.T) {
	// ── ARRANGE: 1 lamp in stock, 5 customers each with it in their cart ──
	conn := newTestDB(t)
	ctx := context.Background()
	products, cart, orders := NewProductStore(conn), NewCartStore(conn), NewOrderStore(conn)
	lamp := seedProduct(t, products, 4000, 1)

	const buyers = 5
	userIDs := make([]string, buyers)
	for i := range buyers {
		u := seedUser(t, NewUserStore(conn), fmt.Sprintf("buyer%d@example.com", i))
		if err := cart.SetQuantity(ctx, u.ID, lamp.ID, 1); err != nil {
			t.Fatalf("setup: add to cart: %v", err)
		}
		userIDs[i] = u.ID
	}

	// ── ACT: all 5 check out at the same instant ──
	start := make(chan struct{})
	errs := make([]error, buyers)
	var wg sync.WaitGroup
	for i := range buyers {
		wg.Go(func() {
			<-start // wait for the starting gun
			_, errs[i] = orders.Checkout(ctx, userIDs[i])
		})
	}
	close(start) // fire: release every goroutine at once
	wg.Wait()    // wait until all 5 have finished

	// ── ASSERT: exactly one winner, everyone else told "out of stock" ──
	wins, outOfStock := 0, 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrOutOfStock):
			outOfStock++
		default:
			t.Errorf("buyer %d: unexpected error: %v", i, err)
		}
	}
	if wins != 1 {
		t.Errorf("winners = %d, want exactly 1", wins)
	}
	if outOfStock != buyers-1 {
		t.Errorf("out of stock = %d, want %d", outOfStock, buyers-1)
	}

	got, err := products.GetByID(ctx, lamp.ID)
	if err != nil {
		t.Fatalf("reload product: %v", err)
	}
	if got.Stock != 0 {
		t.Errorf("stock = %d, want 0", got.Stock)
	}
}
