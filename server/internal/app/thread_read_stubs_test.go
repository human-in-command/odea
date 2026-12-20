package app

import (
	"context"

	"odea/server/internal/ports"
)

var (
	_ ports.ThreadReadRepository = (*stubLivenessRepo)(nil)
	_ ports.ThreadReadRepository = (*lot1aMsgRepo)(nil)
	_ ports.ThreadReadRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) LoadVisibleThread(context.Context, int64, int64) (ports.VisibleThreadMeta, error) {
	return ports.VisibleThreadMeta{}, nil
}

func (r *lot1aMsgRepo) LoadVisibleThread(context.Context, int64, int64) (ports.VisibleThreadMeta, error) {
	return ports.VisibleThreadMeta{}, nil
}

func (r *entryMandateStubRepo) LoadVisibleThread(context.Context, int64, int64) (ports.VisibleThreadMeta, error) {
	return ports.VisibleThreadMeta{}, nil
}
