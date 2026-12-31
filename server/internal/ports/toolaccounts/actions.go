package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type ActionRepository interface {
	GetActionByID(ctx context.Context, id int64) (domain.Action, error)
	GetActionOwnership(ctx context.Context, actionID int64) (machineID int64, ownerUserID int64, err error)
}

type LaunchRepository interface {
	CreateAction(ctx context.Context, a domain.Action) (domain.Action, error)
}
