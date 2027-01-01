package shared

import "context"

type agreedGesture struct{}

func WithAgreedGesture(ctx context.Context, agreementID int64) context.Context {
	return context.WithValue(ctx, agreedGesture{}, agreementID)
}

func AgreementOf(ctx context.Context) int64 {
	agreementID, _ := ctx.Value(agreedGesture{}).(int64)
	return agreementID
}
