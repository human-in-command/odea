package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestPoolDisablesJITUnlessTheDSNDecides(t *testing.T) {
	pool, dsn := testpg.NewDatabaseWithDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var jit string
	if err := pool.QueryRow(ctx, `SHOW jit`).Scan(&jit); err != nil {
		t.Fatalf("show jit: %v", err)
	}
	if jit != "off" {
		t.Fatalf("pool connection has jit = %q, want off", jit)
	}

	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	custom, err := postgres.NewPool(ctx, dsn+sep+"jit=on")
	if err != nil {
		t.Fatalf("pool with jit=on: %v", err)
	}
	defer custom.Close()
	if err := custom.QueryRow(ctx, `SHOW jit`).Scan(&jit); err != nil {
		t.Fatalf("show jit (custom): %v", err)
	}
	if jit != "on" {
		t.Fatalf("DSN jit=on was overridden: got %q", jit)
	}
}
