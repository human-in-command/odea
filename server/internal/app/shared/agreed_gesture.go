package shared

import (
	"context"

	"odea/server/internal/domain"
)

type agreedGesture struct{}

func withAgreedGesture(ctx context.Context, kept domain.KeptGesture) context.Context {
	return context.WithValue(ctx, agreedGesture{}, kept)
}

func AgreementOf(ctx context.Context) int64 {
	kept, _ := ctx.Value(agreedGesture{}).(domain.KeptGesture)
	return kept.Follows
}

func agreementsGivenTo(ctx context.Context) []domain.GivenAgreement {
	kept, _ := ctx.Value(agreedGesture{}).(domain.KeptGesture)
	return kept.Given
}

type deferredObservation struct{}

func DeferObservation(ctx context.Context) context.Context {
	return context.WithValue(ctx, deferredObservation{}, true)
}

func IsObservationDeferred(ctx context.Context) bool {
	deferred, _ := ctx.Value(deferredObservation{}).(bool)
	return deferred
}
