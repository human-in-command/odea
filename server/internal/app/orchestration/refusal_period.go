package orchestration

// A reading that reports the start of the running period lifts the refusals
// received before it (domain/refusal_period.go).

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/domain"
)

type quotaWindowKey struct{ scope, window string }

func windowKey(scope, window string) quotaWindowKey {
	return quotaWindowKey{strings.ToLower(strings.TrimSpace(scope)), domain.NormalizeQuotaWindow(window)}
}

func readingPeriodStart(quotas []ConnectorToolAccountQuotaInput, now time.Time) *time.Time {
	starts := make([]*time.Time, 0, len(quotas))
	for _, q := range quotas {
		starts = append(starts, q.StartsAt)
	}
	return domain.PeriodStart(starts, now)
}

// settleRefusals clears the refusal windows of acc that predate the period and
// that the reading does not overwrite. held are the refusals of the running
// period a reading without a share must leave in place; lifted says one is over.
func (s *Service) settleRefusals(
	ctx context.Context,
	actor domain.Actor,
	accountID int64,
	quotas []ConnectorToolAccountQuotaInput,
	reliability string,
	now time.Time,
) (held map[quotaWindowKey]domain.QuotaWindow, lifted bool, err error) {
	start := readingPeriodStart(quotas, now)
	if start == nil {
		return nil, false, nil
	}
	read := make(map[quotaWindowKey]bool, len(quotas))
	for _, q := range quotas {
		read[windowKey(q.Scope, q.Window)] = true
	}
	existing, err := s.stores.Quotas.ListQuotasByOwner(ctx, actor.UserID)
	if err != nil {
		return nil, false, err
	}
	held = make(map[quotaWindowKey]domain.QuotaWindow)
	for _, w := range existing {
		if w.ToolAccountID != accountID {
			continue
		}
		key := windowKey(w.Scope, w.WindowName)
		switch {
		case domain.RefusalHoldsInPeriod(w, *start, now):
			held[key] = w
		case domain.RefusalPredatesPeriod(w, *start):
			lifted = true
			if read[key] {
				continue
			}
			if _, err := s.stores.Quotas.UpsertQuota(ctx, actor.UserID, clearedWindow(w, reliability, actor.MachineName, now)); err != nil {
				return nil, false, err
			}
		}
	}
	return held, lifted, nil
}

// clearedWindow is w without the refusal it held.
func clearedWindow(w domain.QuotaWindow, reliability, machine string, now time.Time) domain.QuotaWindow {
	w.Utilization, w.ResetsAt = nil, nil
	w.MeasuredAt, w.Source, w.Reliability, w.Machine = now, "connector", reliability, machine
	return w
}

// liftPause removes the account pause of a refusal that predates the period.
func liftPause(caps []byte, quotas []ConnectorToolAccountQuotaInput, now time.Time) ([]byte, bool) {
	start := readingPeriodStart(quotas, now)
	if start == nil || !domain.PausePredatesPeriod(domain.ReadAccountBackoff(caps), *start) {
		return caps, false
	}
	return domain.WriteAccountBackoff(caps, nil), true
}
