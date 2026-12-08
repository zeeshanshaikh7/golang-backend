package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

type CartItem struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
	Quantity  int    `json:"quantity"`
}

type CartStore struct {
	db *sql.DB
}

func NewCartStore(db *sql.DB) *CartStore {
	return &CartStore{db: db}
}

func (s *CartStore) SetQuantity(ctx context.Context, userID, productID string, qty int) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO cart_items (user_id,product_id,quantity)
	SELECT $1, id, $3
	FROM products
	WHERE id = $2 AND is_active = true
	ON CONFLICT (user_id, product_id)
	DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = now()`, userID, productID, qty)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrNotFound
		}
		return fmt.Errorf("set cart quantity: %w", err)
	}

	n, err := result.RowsAffected()

	if err != nil {
		return fmt.Errorf("set cart quantity: %w", err)
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *CartStore) Remove(ctx context.Context, userID, productID string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`, userID, productID)

	if err != nil {
		return fmt.Errorf("remove cart item: %w", err)
	}

	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove cart item: %w", err)
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *CartStore) List(ctx context.Context, userID string) ([]CartItem, error) {
	rows, err := s.db.QueryContext(ctx, `
	SELECT p.id, p.name, p.price, c.quantity
	FROM cart_items c
	JOIN products p ON p.id = c.product_id
	WHERE c.user_id = $1 AND p.is_active = true
	ORDER BY c.created_at`, userID)

	if err != nil {
		return nil, fmt.Errorf("list cart items: %w", err)
	}
	defer rows.Close()

	cartItems := []CartItem{}

	for rows.Next() {
		var item CartItem
		if err := rows.Scan(&item.ProductID, &item.Name, &item.Price, &item.Quantity); err != nil {
			return nil, fmt.Errorf("list cart items: %w", err)
		}
		cartItems = append(cartItems, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list cart items: %w", err)
	}

	return cartItems, nil
}
