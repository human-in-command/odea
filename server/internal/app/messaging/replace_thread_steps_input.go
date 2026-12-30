package messaging

import "odea/server/internal/domain"

type ReplaceThreadStepsInput struct {
	ThreadID int64
	Version  string
	Steps    []domain.ThreadStepInput
}
