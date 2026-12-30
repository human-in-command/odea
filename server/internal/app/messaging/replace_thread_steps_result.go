package messaging

import "odea/server/internal/domain"

type ReplaceThreadStepsResult struct {
	ThreadID         int64
	Steps            []domain.ThreadStep
	Version          string
	SystemMessageIDs []int64
}
