package store

import "errors"

var (
	ErrNotFound     = errors.New("resource not found")
	ErrEmailTaken   = errors.New("email already registered")
	ErrCartEmpty    = errors.New("cart is empty")
	ErrOutOfStock   = errors.New("product is out of stock")
	ErrNotPending   = errors.New("order is not pending")
	ErrNotPaid      = errors.New("order is not paid")
	ErrCannotCancel = errors.New("order cannot be cancelled")
)
