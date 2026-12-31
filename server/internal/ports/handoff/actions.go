package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type ActionRepository interface {
	GetActionByID(ctx context.Context, id int64) (domain.Action, error)
}
