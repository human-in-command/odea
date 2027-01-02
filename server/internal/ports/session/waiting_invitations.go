package session

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type WaitingInvitationRepository interface {
	ListWaitingInvitations(ctx context.Context, agentID int64, now time.Time) ([]domain.WaitingInvitation, error)
	HoldInvitation(ctx context.Context, invitationID int64, now time.Time) (bool, error)
	TellInviter(ctx context.Context, inviterSessionID int64, line string, now time.Time) error
}
