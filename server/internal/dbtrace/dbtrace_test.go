package dbtrace

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestNestedCounterForwardsToParent(t *testing.T) {
	t.Parallel()
	outerCtx, outer := WithCounter(context.Background())
	innerCtx, inner := WithCounter(outerCtx)
	tracer := Tracer{}
	tracer.TraceQueryStart(innerCtx, nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	if inner.Count() != 1 || outer.Count() != 1 {
		t.Fatalf("counts = (inner=%d, outer=%d), want (1, 1)", inner.Count(), outer.Count())
	}
}
