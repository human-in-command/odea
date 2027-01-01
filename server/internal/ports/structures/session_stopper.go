package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SessionStopper interface {
	StopSeatSession(ctx context.Context, session domain.StoppingSession) error
}
