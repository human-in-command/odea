package launch

import (
	"context"

	"odea/server/internal/domain"
)

type LaunchRefusalRecorder interface {
	RecordLaunchRefusal(ctx context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error)
}
