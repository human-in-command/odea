// Package dbtrace counts PostgreSQL round-trips per request so slow-route logs
// can say how many queries a handler issued. It has no dependency on the
// adapters: the pool installs Tracer, handlers attach a counter to the context.
package dbtrace

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
)

type ctxKey struct{}

// Counter counts the queries started under a context carrying it.
type Counter struct {
	n      atomic.Int64
	parent *Counter
}

// Count returns the number of queries started so far.
func (c *Counter) Count() int64 {
	if c == nil {
		return 0
	}
	return c.n.Load()
}

// WithCounter returns a context that counts every query run under it (and also
// forwards counts to any parent counter already attached to ctx).
func WithCounter(ctx context.Context) (context.Context, *Counter) {
	parent, _ := ctx.Value(ctxKey{}).(*Counter)
	c := &Counter{parent: parent}
	return context.WithValue(ctx, ctxKey{}, c), c
}

// Tracer is a pgx.QueryTracer that feeds the Counter found in the context.
type Tracer struct{}

// TraceQueryStart increments the context's counter (and any enclosing parent counters).
func (Tracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	for c, _ := ctx.Value(ctxKey{}).(*Counter); c != nil; c = c.parent {
		c.n.Add(1)
	}
	return ctx
}

// TraceQueryEnd is a no-op.
func (Tracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
