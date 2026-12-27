package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Product struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	Stock       int       `json:"stock"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ProductStore struct {
	db *sql.DB
}

func NewProductStore(db *sql.DB) *ProductStore {
	return &ProductStore{db: db}
}

func (s *ProductStore) Create(ctx context.Context, p *Product) error {
	row := s.db.QueryRowContext(ctx, `INSERT INTO products(name, description, price,stock)
	VALUES ($1, $2, $3, $4)
	RETURNING id, is_active, created_at, updated_at`, p.Name, p.Description, p.Price, p.Stock)

	if err := row.Scan(&p.ID, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return fmt.Errorf("create product: %w", err)
	}

	return nil
}

func (s *ProductStore) GetByID(ctx context.Context, id string) (*Product, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name,description, price,stock,is_active,created_at,updated_at FROM products WHERE id = $1 AND is_active = true;`, id)

	var p Product

	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get product: %w", err)
	}

	return &p, nil
}

func (s *ProductStore) List(ctx context.Context, limit, offset int) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name,description, price,stock,is_active,created_at,updated_at FROM products WHERE is_active = true ORDER BY created_at DESC, id
	LIMIT $1 OFFSET $2`, limit, offset)

	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := []Product{}

	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("list products: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}

	return products, nil

}

func (s *ProductStore) Update(ctx context.Context, p *Product) error {
	row := s.db.QueryRowContext(ctx, `
	UPDATE products
	SET name = $1, description = $2, price = $3, stock = $4, updated_at = now()
	WHERE id = $5
	RETURNING updated_at`, p.Name, p.Description, p.Price, p.Stock, p.ID)

	err := row.Scan(&p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("update product: %w", err)
	}

	return nil
}

func (s *ProductStore) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `
	UPDATE products
	SET is_active  = false, updated_at = now() WHERE id = $1`, id)

	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}

	n, err := result.RowsAffected()

	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *ProductStore) Count(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM products WHERE is_active = true`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count products: %w", err)
	}
	return n, nil
}
