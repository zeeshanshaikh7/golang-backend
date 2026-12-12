package store

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"

	"github.com/zeeshanshaikh7/storefront/internal/db"
)

// newTestDB connects to the test database, makes sure the schema is up
// to date, and empties every table so each test starts clean.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()

	_ = godotenv.Load("../../.env") // tests run inside internal/store
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database test")
	}

	m, err := migrate.New("file://../../migrations", url)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}

	conn, err := db.Connect(url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	_, err = conn.Exec(`TRUNCATE order_items, orders, cart_items, products, users CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return conn
}
