package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type UserLookup interface {
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
	GetUserByLogin(ctx context.Context, login string) (domain.User, error)
}
