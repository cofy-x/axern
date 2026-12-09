package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestWithMaxConnectionsOverridesParsedPoolConfig(t *testing.T) {
	cfg, err := poolConfig("postgres://postgres:postgres@localhost/axern?sslmode=disable")
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}
	WithMaxConnections(48)(cfg)
	if cfg.MaxConns != 48 {
		t.Fatalf("MaxConns = %d, want 48", cfg.MaxConns)
	}
}

func TestWithMaxConnectionsIgnoresNonPositiveValues(t *testing.T) {
	cfg, err := poolConfig("postgres://postgres:postgres@localhost/axern?sslmode=disable")
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}
	want := cfg.MaxConns
	WithMaxConnections(0)(cfg)
	if cfg.MaxConns != want {
		t.Fatalf("MaxConns = %d, want default %d", cfg.MaxConns, want)
	}
}

func TestWithTxPreservesCallbackAndLabelsTransactionErrors(t *testing.T) {
	dsn := os.Getenv("AXERN_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("AXERN_TEST_POSTGRES_DSN is not set")
	}
	ctx := t.Context()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cause := errors.New("operation failed")
	if err := db.WithTx(ctx, "test tx", func(pgx.Tx) error { return cause }); err != cause {
		t.Fatalf("callback error = %v, want original error", err)
	}
	err = db.WithTx(ctx, "test tx", func(tx pgx.Tx) error { return tx.Rollback(ctx) })
	if !errors.Is(err, pgx.ErrTxClosed) || !strings.HasPrefix(err.Error(), "commit test tx: ") {
		t.Fatalf("commit error = %v", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	err = db.WithTx(stopped, "test tx", func(pgx.Tx) error {
		t.Fatal("callback ran after begin failed")
		return nil
	})
	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "begin test tx: ") {
		t.Fatalf("begin error = %v", err)
	}
}
