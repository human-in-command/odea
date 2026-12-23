package orchestration

// The retry of an out-of-credit report that could not be recorded. The
// connector sends it once, so the server keeps it.

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// pendingReport is an out-of-credit report not yet recorded.
type pendingReport struct {
	successLog
	actor domain.Actor
	in    OutOfCreditInput
}

// reportKey names a report: a connector sending it again replaces it.
func reportKey(actor domain.Actor, in OutOfCreditInput) string {
	source := strings.ToLower(strings.TrimSpace(in.Provider))
	if source == "" {
		source = "tool/" + strings.ToLower(strings.TrimSpace(in.Tool))
	}
	return fmt.Sprintf("report:%d:%s:%s:%s", actor.MachineID, source,
		domain.NormalizeQuotaWindow(in.Window), strings.ToLower(strings.TrimSpace(in.Scope)))
}

// deferReport queues a report received at receivedAt when it failed on a read
// or a write, and returns what the connector is answered.
func (s *Service) deferReport(actor domain.Actor, in OutOfCreditInput, receivedAt time.Time, err error) error {
	if !retriableWake(err) {
		return err
	}
	key := reportKey(actor, in)
	s.deferredLogger().Warn("out-of-credit report not recorded, will retry",
		slog.String("retry", key), slog.String("error", err.Error()))
	report := pendingReport{successLog: successLog{ownerUserID: actor.UserID}, actor: actor, in: in}
	s.deferRetry(key, deferredEntry{failedAt: receivedAt, report: &report})
	return domain.ReadFailed(err)
}

// retryReport records a queued report, dated from its arrival. A nil error
// means the entry is settled: recorded, or no longer wanted.
func (s *Service) retryReport(ctx context.Context, key string, entry *deferredEntry) error {
	r := entry.report
	_, err := s.recordOutOfCredit(ctx, r.actor, r.in, entry.failedAt, func(txCtx context.Context, acc domain.ToolAccount, shared bool, scope, win string) (bool, error) {
		return s.reportStillHolds(txCtx, key, r, entry.failedAt, acc, shared, scope, win)
	})
	if retriableWake(err) {
		return err
	}
	if err != nil {
		s.deferredLogger().Warn("retry given up", slog.String("retry", key), slog.String("error", err.Error()))
	}
	return nil
}

// reportStillHolds reports false when something newer than the report says the
// account works or is already measured. A shared report gives way, for this account
// only, to any newer share measured on it.
func (s *Service) reportStillHolds(
	ctx context.Context,
	key string,
	r *pendingReport,
	receivedAt time.Time,
	acc domain.ToolAccount,
	shared bool,
	scope, win string,
) (bool, error) {
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, r.actor.UserID)
	if err != nil {
		return false, err
	}
	for _, q := range quotas {
		if q.ToolAccountID != acc.ID || !q.MeasuredAt.After(receivedAt) {
			continue
		}
		sameWindow := q.Scope == scope && domain.NormalizeQuotaWindow(q.WindowName) == win
		if sameWindow || (shared && q.Utilization != nil) {
			return false, nil
		}
	}
	successes, overtaken := s.deferred.successesOf(&r.successLog)
	if overtaken {
		s.deferredLogger().Warn("retry given up", slog.String("retry", key), slog.String("error", tooManySuccesses))
		return false, nil
	}
	succeeded, err := s.accountSucceeded(ctx, successes, acc.ID, shared)
	return !succeeded, err
}
