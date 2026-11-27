package store

import (
	"context"
	"database/sql"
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
