package orchestration

// A reading that reports the start of the running period lifts the refusals
// received before it (domain/refusal_period.go).

import (
	"context"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
)

type quotaWindowKey struct{ scope, window string }

func windowKey(scope, window string) quotaWindowKey {
	return quotaWindowKey{strings.ToLower(strings.TrimSpace(scope)), window}
}

func readingPeriodStart(quotas []ConnectorToolAccountQuotaInput, now time.Time) *time.Time {
	starts := make([]*time.Time, 0, len(quotas))
	for _, q := range quotas {
		starts = append(starts, q.StartsAt)
	}
	return domain.PeriodStart(starts, now)
}

// settleRefusals clears refusal windows of acc that predate the period or are
// lifted by a newer reading of their scope, and that the reading does not overwrite.
func (s *Service) settleRefusals(
	ctx context.Context,
	actor domain.Actor,
	accountID int64,
	quotas []ConnectorToolAccountQuotaInput,
	reliability string,
	now time.Time,
) (held map[quotaWindowKey]domain.QuotaWindow, lifted bool, err error) {
	if len(quotas) == 0 {
		return nil, false, nil
	}
	start := readingPeriodStart(quotas, now)
	read := make(map[quotaWindowKey]bool, len(quotas))
	reading := make([]domain.QuotaWindow, 0, len(quotas))
	for _, q := range quotas {
		read[windowKey(q.Scope, q.Window)] = true
		reading = append(reading, domain.QuotaWindow{
			Scope:       strings.ToLower(strings.TrimSpace(q.Scope)),
			WindowName:  q.Window,
			Utilization: q.Utilization,
			ResetsAt:    q.ResetsAt,
			MeasuredAt:  now,
		})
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
		case domain.RefusalLiftedByReading(w, reading, now):
			lifted = true
			if read[key] {
				continue
			}
			if _, err := s.stores.Quotas.UpsertQuota(ctx, actor.UserID, clearedWindow(w, reliability, actor.MachineName, now)); err != nil {
				return nil, false, err
			}
		case start != nil && domain.RefusalHoldsInPeriod(w, *start, now):
			held[key] = w
		case start != nil && domain.RefusalPredatesPeriod(w, *start):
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

// liftPause removes the pauses of refusals that predate their quota's period.
func liftPause(caps []byte, quotas []ConnectorToolAccountQuotaInput, now time.Time) ([]byte, bool) {
	lifted := false
	for _, quota := range domain.PauseKeys(caps) {
		reading := quotas
		if quota != "" {
			reading = slices.DeleteFunc(slices.Clone(quotas), func(q ConnectorToolAccountQuotaInput) bool {
				return windowKey(q.Scope, "").scope != quota
			})
		}
		start := readingPeriodStart(reading, now)
		if start == nil || !domain.PausePredatesPeriod(domain.ReadAccountBackoff(caps, quota), *start) {
			continue
		}
		caps, lifted = domain.WriteAccountBackoff(caps, quota, nil), true
	}
	return caps, lifted
}
