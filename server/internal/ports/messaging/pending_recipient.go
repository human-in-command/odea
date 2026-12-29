package messaging

import (
	"time"

	"odea/server/internal/domain"
)

type PendingRecipientRow struct {
	RequestID   int64
	Handle      string
	DisplayName string
	SessionCode string
	SessionRole string
	State       domain.PendingRequestRecipientState
	Excerpt     string
	CreatedAt   time.Time
}
