package messaging

import (
	"context"

	"odea/server/internal/domain"
)

// UserLookup resolves user records by ID or login for messaging authorization.
type UserLookup interface {
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
	GetUserByLogin(ctx context.Context, login string) (domain.User, error)
}
