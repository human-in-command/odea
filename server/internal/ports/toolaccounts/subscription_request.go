package toolaccounts

import (
	"odea/server/internal/domain"
)

type SubscriptionRequest struct {
	domain.SubscriptionRequest
	Label   string
	Machine string
}
