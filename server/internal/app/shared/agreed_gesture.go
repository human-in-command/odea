package shared

import "context"

type agreedGesture struct{}

func WithAgreedGesture(ctx context.Context) context.Context {
	return context.WithValue(ctx, agreedGesture{}, true)
}

func isAgreed(ctx context.Context) bool {
	agreed, _ := ctx.Value(agreedGesture{}).(bool)
	return agreed
}
