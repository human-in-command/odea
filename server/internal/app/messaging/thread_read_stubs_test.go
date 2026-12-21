package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadReadRepository = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadReadRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) LoadVisibleThread(context.Context, int64, int64) (messagingports.VisibleThreadMeta, error) {
	return messagingports.VisibleThreadMeta{}, nil
}

func (r *entryMandateStubRepo) LoadVisibleThread(context.Context, int64, int64) (messagingports.VisibleThreadMeta, error) {
	return messagingports.VisibleThreadMeta{}, nil
}
