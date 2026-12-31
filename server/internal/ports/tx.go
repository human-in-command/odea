package ports

import "context"

type TxOptions struct {
	ReadOnly bool
}

// Repository methods use the transaction carried by ctx, or the pool otherwise. Nested WithinTx reuses it (or a savepoint).
// A panic or error rolls back. Publish domain events after WithinTx returns nil, never inside fn.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
	WithinTxOptions(ctx context.Context, opts TxOptions, fn func(ctx context.Context) error) error
}
