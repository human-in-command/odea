package handoff

import (
	"context"
	"strconv"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type stubTxManager struct{}

func (stubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (stubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubClock struct {
	now time.Time
}

func (c stubClock) Now() time.Time { return c.now }

type recordingBus struct {
	events []ports.Event
}

func (b *recordingBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *recordingBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

type stubSessionRepo struct {
	orchestrationports.SessionStore
	sess domain.SessionDetail
}

func (r *stubSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if id != r.sess.ID {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return r.sess, nil
}

func numericSessionID(_ context.Context, _ domain.Actor, raw string) (int64, error) {
	return strconv.ParseInt(raw, 10, 64)
}
