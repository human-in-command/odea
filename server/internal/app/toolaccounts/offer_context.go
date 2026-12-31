package toolaccounts

import (
	"context"
)

type OfferKey struct{}

// isOfferContext reports whether a selection runs to describe a machine, not to
// launch: it then leaves no trace.
func isOfferContext(ctx context.Context) bool {
	offer, _ := ctx.Value(OfferKey{}).(bool)
	return offer
}
