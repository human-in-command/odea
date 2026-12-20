package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var _ ports.SessionUsageRepository = (*f1StubSessionRepo)(nil)

func (r *f1StubSessionRepo) ListOwnerRepoColors(context.Context, int64) (map[string]int, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUsageSessions(context.Context, int64, time.Time, time.Time) ([]ports.UsageSessionRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListSessionSpawnActions(context.Context, []int64) ([]ports.SessionSpawnActionRow, error) {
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
func (r *f1StubSessionRepo) ListSessionMessageCounts(context.Context, []int64, time.Time, time.Time) (map[int64]ports.SessionMessageCounts, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListOwnerAccountCycleVolumes(context.Context, int64, []ports.AccountCycleQuery) ([]domain.UsageCycleVolume, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListOwnerQuotaHistoryInRange(context.Context, int64, time.Time, time.Time) ([]domain.QuotaHistorySample, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListOwnerAccountUsageSummary(context.Context, int64, time.Time) (ports.OwnerAccountUsageSummary, error) {
	return ports.OwnerAccountUsageSummary{}, nil
}

func (r *f1StubSessionRepo) ListOwnerHandoffUsage(context.Context, int64, time.Time, time.Time) ([]ports.HandoffUsageRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) GetSessionMinuteDetail(context.Context, int64, int64, time.Time, time.Time) (ports.SessionMinuteDetail, error) {
	return ports.SessionMinuteDetail{}, nil
}

func (r *f1StubSessionRepo) ListSessionLineage(context.Context, int64, []int64) (ports.SessionLineageData, error) {
	return ports.SessionLineageData{}, nil
}

func (r *f1StubSessionRepo) ListOwnerUsageAccounts(context.Context, int64, time.Time) ([]ports.UsageAccountRow, error) {
	return nil, nil
}
func (r *f1StubSessionRepo) ListUsageCacheMinutes(context.Context, []int64, time.Time, time.Time) (map[int64][]domain.UsageCacheMinute, error) {
	return nil, nil
}
