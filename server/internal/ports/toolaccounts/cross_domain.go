package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type MachineLookup interface {
	ListMachines(ctx context.Context, ownerUserID int64, includeRetired bool) ([]domain.Machine, error)
}

type SessionStore interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
	FindActiveSessionByKey(ctx context.Context, machineID int64, sessionKey string) (domain.SessionDetail, error)
}
