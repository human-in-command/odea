package handoff

import (
	"context"

	"odea/server/internal/domain"
)

type LaunchRepository interface {
	CreateAction(ctx context.Context, a domain.Action) (domain.Action, error)
}
