package worker

import (
	"context"

	"odea/server/internal/domain"
)

type ReleaseSource interface {
	LatestRelease(ctx context.Context) (domain.PublishedRelease, error)
}
