package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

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
