package launch

import (
	"context"

	"odea/server/internal/domain"
)

type MajorConfirmationRepository interface {
	RecordMajorConfirmation(ctx context.Context, conf domain.MajorConfirmation) error
}
