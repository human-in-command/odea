package runtime

import (
	"context"

	"odea/server/internal/domain"
)

type SessionStore interface {
	GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error)
}
