package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionUsageRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListOwnerRepoColors(context.Context, int64) (map[string]int, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUsageSessions(context.Context, int64, time.Time, time.Time) ([]sessionports.UsageSessionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListSessionSpawnActions(context.Context, []int64) ([]sessionports.SessionSpawnActionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListThreadSubjectsByIDs(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) GetOldestActivityMinute(context.Context) (*time.Time, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUsageMinuteSamples(context.Context, []int64, time.Time, time.Time, float64, int64) (map[int64][]domain.UsageMinuteSample, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListSessionMessageCounts(context.Context, []int64, time.Time, time.Time) (map[int64]sessionports.SessionMessageCounts, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListOwnerAccountCycleVolumes(context.Context, int64, []sessionports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListOwnerQuotaHistoryInRange(context.Context, int64, time.Time, time.Time) ([]domain.QuotaHistorySample, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListOwnerAccountUsageSummary(context.Context, int64, time.Time) (sessionports.OwnerAccountUsageSummary, error) {
	return sessionports.OwnerAccountUsageSummary{}, nil
}

func (r *f1StubSessionRepo) ListOwnerHandoffUsage(context.Context, int64, time.Time, time.Time) ([]sessionports.HandoffUsageRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) GetSessionMinuteDetail(context.Context, int64, int64, time.Time, time.Time) (sessionports.SessionMinuteDetail, error) {
	return sessionports.SessionMinuteDetail{}, nil
}

func (r *f1StubSessionRepo) ListSessionLineage(context.Context, int64, []int64) (sessionports.SessionLineageData, error) {
	return sessionports.SessionLineageData{}, nil
}

func (r *f1StubSessionRepo) ListOwnerUsageAccounts(context.Context, int64, time.Time) ([]sessionports.UsageAccountRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUsageCacheMinutes(context.Context, []int64, time.Time, time.Time) (map[int64][]domain.UsageCacheMinute, error) {
	return nil, nil
}
