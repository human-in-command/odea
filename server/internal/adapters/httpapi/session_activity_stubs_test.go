package httpapi

import (
	"context"
	"time"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionActivityRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListVisibleActivitySessions(context.Context, bool, int64, string) ([]sessionports.ActivitySessionRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListSessionLastMessages(context.Context, []int64, bool, int64) (map[int64]time.Time, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) SumSessionActivityMinutesSince(context.Context, []int64, time.Time) (map[int64]sessionports.ActivityHourSummary, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListActivityHistoryMinutes(context.Context, time.Time, time.Time, int64, string) ([]sessionports.ActivityMinuteRow, error) {
	return nil, nil
}
