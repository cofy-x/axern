package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestChangeListenerRoutesByKeyAndRecoversAfterDisconnect(t *testing.T) {
	dsn := os.Getenv("AXERN_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("AXERN_TEST_POSTGRES_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	channel := fmt.Sprintf("axern_test_watch_%d", time.Now().UnixNano())
	unavailable := errors.New("test listener unavailable")
	listener := db.Listen(channel, "test", unavailable)
	defer listener.Close()

	subscribe := func(key string) *Subscription {
		t.Helper()
		sub, err := listener.Subscribe(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return sub
	}
	notify := func(key string) {
		t.Helper()
		if _, err := db.Pool().Exec(ctx, "SELECT pg_notify($1, $2)", channel, key); err != nil {
			t.Fatal(err)
		}
	}

	first, other := subscribe("first"), subscribe("other")
	notify("first")
	if err := first.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	// Wait until fanout of the first notification has finished before checking
	// the unrelated subscription. A later disconnect also wakes both keys.
	listener.mu.Lock()
	select {
	case <-other.changes:
		t.Error("change also signaled the unrelated key")
	default:
	}
	listener.mu.Unlock()
	// The LISTEN text identifies only the connection created for this test.
	var stopped bool
	if err := db.Pool().QueryRow(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND query = $1`, "LISTEN "+pgx.Identifier{channel}.Sanitize()).Scan(&stopped); err != nil || !stopped {
		t.Fatalf("disconnect listener: stopped=%v err=%v", stopped, err)
	}
	if err := other.Wait(ctx); !errors.Is(err, unavailable) {
		t.Fatalf("unrelated key woke with %v, want disconnect", err)
	}
	if err := first.Wait(ctx); !errors.Is(err, unavailable) {
		t.Fatalf("disconnected subscriber got %v", err)
	}

	recovered := subscribe("first")
	first.Close() // Closing a stale subscription must leave the replacement active.
	notify("first")
	if err := recovered.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	listener.Close()
	if err := recovered.Wait(ctx); !errors.Is(err, unavailable) {
		t.Fatalf("closed listener woke subscriber with %v", err)
	}
	if _, err := listener.Subscribe(ctx, "first"); !errors.Is(err, unavailable) {
		t.Fatalf("subscribe to closed listener: %v", err)
	}
}
