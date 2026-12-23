package orchestration

// The retry of the pause of a free account. A pause written late never goes
// over a success the account had since its failure.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"odea/server/internal/domain"
)

// pauseSuccess is a launch or a turn that succeeded while a pause was pending:
// the action of the launch, or the session of the turn.
type pauseSuccess struct {
	ownerUserID, machineID int64
	act                    *domain.Action
	sess                   *domain.SessionDetail
}

// sameAs reports whether two successes tell the same thing: the same session, or
// launches aimed at the same account on the same machine.
func (a pauseSuccess) sameAs(b pauseSuccess) bool {
	if a.machineID != b.machineID {
		return false
	}
	if a.sess != nil || b.sess != nil {
		return a.sess != nil && b.sess != nil && a.sess.ID == b.sess.ID
	}
	return sameID(a.act.TargetToolAccountID, b.act.TargetToolAccountID) &&
		sameID(a.act.TargetInstallationID, b.act.TargetInstallationID) &&
		bytes.Equal(a.act.Parameters, b.act.Parameters)
}

func sameID(a, b *int64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// successLog is what succeeded for an owner while an entry was pending.
type successLog struct {
	ownerUserID int64
	successes   []pauseSuccess
	// overtaken: more successes than kept, so the entry is no longer safe to apply.
	overtaken bool
}

// pendingPause is a pause not yet written. accountID is 0 while the account
// could not be read.
type pendingPause struct {
	successLog
	machineID int64
	accountID int64
	act       domain.Action
	reason    string
	minUntil  *time.Time
}

const tooManySuccesses = "too many successes since the failure to tell whether this account had one"

func accountPauseKey(accountID int64) string { return fmt.Sprintf("pause:account:%d", accountID) }

func actionPauseKey(actionID int64) string { return fmt.Sprintf("pause:action:%d", actionID) }

// deferPause queues the pause of a failure that happened at failedAt.
func (s *Service) deferPause(key string, pause pendingPause, failedAt time.Time, cause error) {
	s.deferredLogger().Warn("free account pause not written, will retry", "retry", key, "error", cause)
	s.deferRetry(key, deferredEntry{failedAt: failedAt.UTC(), pause: &pause})
}

// noteFreeAccountSuccess records a success on every pending pause and report;
// the retry tells which account it was, once that can be read.
func (s *Service) noteFreeAccountSuccess(success pauseSuccess) {
	l := &s.deferred
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, entry := range l.entries {
		p := entry.successLog()
		if p == nil || p.ownerUserID != success.ownerUserID || slices.ContainsFunc(p.successes, success.sameAs) {
			continue
		}
		if len(p.successes) >= domain.DeferredRetrySuccesses {
			p.overtaken = true
			continue
		}
		p.successes = append(p.successes, success)
	}
}

// successesOf copies what was recorded on a pending entry.
func (l *deferredList) successesOf(p *successLog) ([]pauseSuccess, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(p.successes), p.overtaken
}

// retryPause writes a queued pause, dated from its failure. A nil error means
// the entry is settled: written, or no longer wanted.
func (s *Service) retryPause(ctx context.Context, key string, entry *deferredEntry) error {
	p := entry.pause
	acc, ok, err := s.resolveActionFreeAccount(ctx, p.ownerUserID, p.machineID, p.act)
	if err != nil || !ok {
		return err
	}
	// One pause per account: a newer one queued under it wins.
	if own := accountPauseKey(acc.ID); own != key && s.deferred.newerThan(own, entry.failedAt) {
		return nil
	}
	if prev := domain.ReadAccountBackoff(acc.Capabilities); prev != nil && prev.At.After(entry.failedAt) {
		return nil
	}
	successes, overtaken := s.deferred.successesOf(&p.successLog)
	if overtaken {
		s.deferredLogger().Warn("retry given up",
			slog.String("retry", key),
			slog.String("error", tooManySuccesses),
		)
		return nil
	}
	succeeded, err := s.accountSucceeded(ctx, successes, acc.ID)
	if err != nil || succeeded {
		return err
	}
	return s.recordFreeAccountBackoffInTx(ctx, acc, p.reason, p.minUntil, entry.failedAt)
}

func (l *deferredList) newerThan(key string, failedAt time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	return e != nil && e.failedAt.After(failedAt)
}

// accountSucceeded reports whether one of the successes ran on the account.
func (s *Service) accountSucceeded(ctx context.Context, successes []pauseSuccess, accountID int64) (bool, error) {
	for _, success := range successes {
		act := success.act
		if act == nil {
			found, err := s.stores.SpawnActions.FindSpawnActionForSession(ctx, success.sess.ID, success.machineID, success.sess.SessionKey)
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			if err != nil {
				return false, err
			}
			act = &found
		}
		acc, _, err := s.resolveActionFreeAccount(ctx, success.ownerUserID, success.machineID, *act)
		if err != nil {
			return false, err
		}
		if acc.ID == accountID {
			return true, nil
		}
	}
	return false, nil
}
