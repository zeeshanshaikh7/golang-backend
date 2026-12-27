package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type OrderItem struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
}

type Order struct {
	ID        string      `json:"id"`
	UserID    string      `json:"user_id"`
	Status    string      `json:"status"`
	Total     int64       `json:"total"`
	CreatedAt time.Time   `json:"created_at"`
	Items     []OrderItem `json:"items,omitempty"`
}

type OrderStore struct {
	db *sql.DB
}

func NewOrderStore(db *sql.DB) *OrderStore {
	return &OrderStore{db: db}
}

func (s *OrderStore) Checkout(ctx context.Context, userID string) (*Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("checkout: begin: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
	SELECT c.product_id, c.quantity, p.price, p.stock
	FROM cart_items c
	JOIN products p ON p.id = c.product_id
	WHERE c.user_id = $1 AND p.is_active = true`, userID)

	if err != nil {
		return nil, fmt.Errorf("checkout: query cart items: %w", err)
	}

	type lineItem struct {
		ProductID string
		Quantity  int
		Price     int64
		Stock     int
	}

	var items []lineItem
	for rows.Next() {
		var item lineItem
		if err := rows.Scan(&item.ProductID, &item.Quantity, &item.Price, &item.Stock); err != nil {
			rows.Close()
			return nil, fmt.Errorf("checkout: scan cart item: %w", err)
		}
		items = append(items, item)
	}

	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("checkout: rows error: %w", err)
	}

	if len(items) == 0 {
		return nil, ErrCartEmpty
	}

	for _, item := range items {
		result, err := tx.ExecContext(ctx, `
		UPDATE products
		SET stock = stock - $1, updated_at = now()
		WHERE id = $2 AND stock >= $1`, item.Quantity, item.ProductID)

		if err != nil {
			return nil, fmt.Errorf("checkout: update stock for product %s: %w", item.ProductID, err)
		}

		n, err := result.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("checkout: update stock: %w", err)
		}

		if n == 0 {
			return nil, ErrOutOfStock
		}
	}

	var total int64
	for _, item := range items {
		total += item.Price * int64(item.Quantity)
	}

	order := &Order{UserID: userID, Total: total}

	err = tx.QueryRowContext(ctx, `
	INSERT INTO orders (user_id, total) VALUES ($1, $2)
	RETURNING id, status, created_at`, userID, total).Scan(&order.ID, &order.Status, &order.CreatedAt)

	if err != nil {
		return nil, fmt.Errorf("checkout: insert order: %w", err)
	}

	for _, item := range items {
		_, err := tx.ExecContext(ctx, `
		INSERT INTO order_items (order_id, product_id, quantity, unit_price)
		VALUES ($1, $2, $3, $4)`, order.ID, item.ProductID, item.Quantity, item.Price)
		if err != nil {
			return nil, fmt.Errorf("checkout: insert order item: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
	DELETE FROM cart_items WHERE user_id = $1`, userID); err != nil {
		return nil, fmt.Errorf("checkout: clear cart: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("checkout: commit: %w", err)
	}

	return order, nil
}

func (s *OrderStore) ListByUser(ctx context.Context, userID string) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, `
	SELECT id, user_id, status, total, created_at
	FROM orders
	WHERE user_id = $1
	ORDER BY created_at DESC`, userID)

	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := []Order{}

	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.Total, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("list orders: %w", err)
		}
		orders = append(orders, o)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}

	return orders, nil
}

func (s *OrderStore) GetByID(ctx context.Context, orderID, userID string) (*Order, error) {
	row := s.db.QueryRowContext(ctx, `
	SELECT id, user_id, status, total, created_at
	FROM orders
	WHERE id = $1 AND user_id = $2`, orderID, userID)

	var o Order

	err := row.Scan(&o.ID, &o.UserID, &o.Status, &o.Total, &o.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
	SELECT oi.product_id, p.name, oi.quantity, oi.unit_price
	FROM order_items oi
	JOIN products p ON p.id = oi.product_id
	WHERE oi.order_id = $1
	ORDER BY p.name`, o.ID)

	if err != nil {
		return nil, fmt.Errorf("get order item: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item OrderItem
		if err := rows.Scan(&item.ProductID, &item.Name, &item.Quantity, &item.UnitPrice); err != nil {
			return nil, fmt.Errorf("get order item: %w", err)
		}
		o.Items = append(o.Items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get order item: %w", err)
	}

	return &o, nil
}

func (s *OrderStore) Pay(ctx context.Context, orderID, userID string) (*Order, error) {
	var o Order

	row := s.db.QueryRowContext(ctx, `
	UPDATE orders
	SET status = 'paid', updated_at = now()
	WHERE id = $1 AND user_id = $2 AND status = 'pending'
	RETURNING id, user_id, status, total, created_at`, orderID, userID)

	err := row.Scan(&o.ID, &o.UserID, &o.Status, &o.Total, &o.CreatedAt)

	if err == nil {
		return &o, nil // paid
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("pay order: %w", err)
	}

	var status string
	err = s.db.QueryRowContext(ctx, `
	SELECT status FROM orders WHERE id = $1 AND user_id = $2`,
		orderID, userID).Scan(&status)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound // doesn't exist, or not yours → 404
	}

	if err != nil {
		return nil, fmt.Errorf("pay order: %w", err)
	}

	return nil, ErrNotPending
}

func (s *OrderStore) Ship(ctx context.Context, orderID string) (*Order, error) {
	var o Order
	err := s.db.QueryRowContext(ctx, `
	UPDATE orders
	SET status = 'shipped', updated_at=now()
	WHERE id = $1 AND status = 'paid'
	RETURNING id, user_id, status, total, created_at`, orderID).Scan(&o.ID, &o.UserID, &o.Status, &o.Total, &o.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		var status string
		err := s.db.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&status)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound // no such order → 404
		}

		if err != nil {
			return nil, fmt.Errorf("ship order: %w", err)
		}

		return nil, ErrNotPaid
	}

	if err != nil {
		return nil, fmt.Errorf("ship order: %w", err)
	}

	return &o, nil
}

func (s *OrderStore) CancelByCustomer(ctx context.Context, orderID string, userID string) (*Order, error) {
	return s.cancel(ctx, orderID, &userID, []string{"pending"})
}

func (s *OrderStore) CancelByAdmin(ctx context.Context, orderID string) (*Order, error) {
	return s.cancel(ctx, orderID, nil, []string{"pending", "paid"})
}

func (s *OrderStore) cancel(ctx context.Context, orderId string, ownerID *string, allowed []string) (*Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf("cancel order: begin: %w", err)
	}
	defer tx.Rollback()

	var o Order
	err = tx.QueryRowContext(ctx, `
	UPDATE orders
	SET status = 'cancelled', updated_at = now()
	WHERE id = $1
		AND status = ANY($2)
		AND ($3::uuid IS NULL OR user_id = $3)
		RETURNING id, user_id, status, total, created_at`,
		orderId, allowed, ownerID).Scan(&o.ID, &o.UserID, &o.Status, &o.Total, &o.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		// nothing cancelled; find out why only to choose error
		var status string
		err = tx.QueryRowContext(ctx, `
		SELECT status
		FROM orders
		WHERE id = $1 AND ($2::uuid IS NULL OR user_id = $2)`, orderId, ownerID).Scan(&status)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound // missing or not yours
		}

		if err != nil {
			return nil, fmt.Errorf("cancel order: %w", err)
		}

		return nil, ErrCannotCancel
	}

	if err != nil {
		return nil, fmt.Errorf("cancel order: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
	UPDATE products p
	SET stock = p.stock + oi.quantity, updated_at=now()
	FROM order_items oi
	WHERE oi.order_id = $1 AND p.id = oi.product_id`, orderId)

	if err != nil {
		return nil, fmt.Errorf("cancel order: restock: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("cancel order: commit: %w", err)
	}

	return &o, nil
}

func (s *OrderStore) ExpiredPendingIDs(ctx context.Context, cutoff time.Time, limit int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
	SELECT id FROM orders
		WHERE status = 'pending' AND created_at < $1
		ORDER BY created_at
		LIMIT $2`, cutoff, limit)

	if err != nil {
		return nil, fmt.Errorf("expired orders: %w", err)
	}
	defer rows.Close()

	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("expired orders: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("expired orders: %w", err)
	}
	return ids, nil
}

// CancelExpired cancels an order only if it is still pending, and puts its stock back.
func (s *OrderStore) CancelExpired(ctx context.Context, orderID string) (*Order, error) {
	return s.cancel(ctx, orderID, nil, []string{"pending"})
}
