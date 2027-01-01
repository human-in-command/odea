package structures

import (
	"context"

	"odea/server/internal/domain"
)

type OwnerRepository interface {
	GetOwnerHuman(ctx context.Context, ownerUserID int64) (domain.WelcomeAskHuman, error)
}
