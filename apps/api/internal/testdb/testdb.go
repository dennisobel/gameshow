// Package testdb gives a test its own empty Postgres database.
//
// The tests that matter most for the question bank are about SQL: a unique
// constraint, a backfill, a transaction that has to roll back. A fake cannot
// catch those. They need the real thing.
//
// Set TEST_DATABASE_URL to a Postgres you do not mind tests creating databases
// on (the compose one will do: see `make test-api-db`). Each test gets a database
// of its own, so tests cannot see each other's rows and none depends on the order
// they run in. Without the variable the tests are skipped, so `go test ./...`
// still passes on a machine with no database.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// New returns a store on a fresh database with every migration applied.
func New(t *testing.T) *store.Store {
	t.Helper()
	st := Empty(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := st.Migrate(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

// Empty returns a store on a fresh database with nothing in it, for the test
// that applies migrations itself.
func Empty(t *testing.T) *store.Store {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping a test that needs a real Postgres")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	var suffix [6]byte
	_, _ = rand.Read(suffix[:])
	name := "otb_test_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("create test database: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	st, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		st.Close()
		bg, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		_, _ = admin.Exec(bg, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
		_ = admin.Close(bg)
	})
	return st
}
