package content

import (
	"context"

	"odea/server/internal/domain"
)

type SecretShareRepository interface {
	GetSecretShareParty(ctx context.Context, threadID, sessionID int64) (domain.SecretShareParty, error)
}
