package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/zeeshanshaikh7/storefront/internal/store"
)

type OrderExpirer struct {
	orders   *store.OrderStore
	maxAge   time.Duration // how long an order may stay pending
	interval time.Duration // how often to check
	batch    int           // max orders per check
}

func NewOrderExpirer(orders *store.OrderStore, maxAge, interval time.Duration) *OrderExpirer {
	return &OrderExpirer{orders: orders, maxAge: maxAge, interval: interval, batch: 100}
}

func (e *OrderExpirer) Run(ctx context.Context) {
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("order expirer stopped")
			return
		case <-ticker.C:
			e.runOnce(ctx)
		}
	}
}

func (e *OrderExpirer) runOnce(ctx context.Context) {
	cutoff := time.Now().Add(-e.maxAge)

	ids, err := e.orders.ExpiredPendingIDs(ctx, cutoff, e.batch)
	if err != nil {
		slog.ErrorContext(ctx, "find expired orders failed", "err", err)
		return
	}

	expired := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			return // shutting down: stop between orders, not in the middle of one
		}
		_, err := e.orders.CancelExpired(ctx, id)
		switch {
		case err == nil:
			expired++
		case errors.Is(err, store.ErrCannotCancel):
			// paid (or cancelled) since we listed it: nothing to do
		default:
			slog.ErrorContext(ctx, "expire order failed", "order_id", id, "err", err)
		}
	}
	if expired > 0 {
		slog.InfoContext(ctx, "expired unpaid orders", "count", expired)
	}
}
