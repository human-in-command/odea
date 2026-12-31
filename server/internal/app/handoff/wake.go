package handoff

// Which hibernated handoffs wake, and the retry of a wake-up that could not
// read or write.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

func threadWakeKey(threadID int64) string { return fmt.Sprintf("wake:thread:%d", threadID) }

func lineWakeKey(threadID, sessionID int64) string {
	return fmt.Sprintf("wake:line:%d:%d", threadID, sessionID)
}

// wakeKeyOf is the retry key of a list-level wake-up: one per thread, and one
// per lineage, so that a retry of a lineage never widens to the thread.
func wakeKeyOf(req orchestrationapp.WakeRequest) string {
	if req.Lineage != 0 {
		return lineWakeKey(req.ThreadID, req.Lineage)
	}
	return threadWakeKey(req.ThreadID)
}

func handoffWakeKey(handoffID int64) string { return fmt.Sprintf("wake:handoff:%d", handoffID) }

// WakeHibernatedHandoffsForThread atomically wakes all hibernated handoffs
// participating in threadID (excluding excludeSessionID). ClaimHibernatedHandoffForLaunch
// moves the handoff row out of hibernated under a conditional update so concurrent
// messages never double-launch; a failed or refused launch rolls the claim back
// and keeps the handoff hibernated for a later wake.
func (s *Service) WakeHibernatedHandoffsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) (int, error) {
	if threadID <= 0 {
		return 0, nil
	}
	woken, _, err := s.wakeThreadNow(ctx, orchestrationapp.WakeRequest{ThreadID: threadID, Exclude: excludeSessionID, Always: true})
	return woken, err
}

// WakeHibernatedHandoffsForMessage wakes the hibernated handoffs of a thread
// after a message (all on a human or untargeted agent message; only addressed
// or mentioned ones on a targeted agent message).
func (s *Service) WakeHibernatedHandoffsForMessage(
	ctx context.Context,
	threadID int64,
	excludeSessionID *int64,
	msg domain.Message,
	replyParentSession *int64,
	humanAuthor bool,
) (int, []domain.SleepingSession, error) {
	if threadID <= 0 {
		return 0, nil, nil
	}
	req := orchestrationapp.WakeRequest{ThreadID: threadID, Exclude: excludeSessionID, Always: humanAuthor}
	if !humanAuthor {
		req.Messages = []orchestrationapp.WokenMessage{{Msg: msg, ReplyParent: replyParentSession}}
	}
	return s.wakeThreadNow(ctx, req)
}

// WakeHibernatedLineOfSession wakes the sleeping handoffs, in one thread, of a
// session and of the successors it relayed to. No other session of the thread
// wakes: an automatic answer is not the person speaking. A failed read is
// retried for the same line.
func (s *Service) WakeHibernatedLineOfSession(ctx context.Context, threadID, sessionID int64) (int, error) {
	if threadID <= 0 || sessionID <= 0 {
		return 0, nil
	}
	woken, _, err := s.wakeThreadNow(ctx, orchestrationapp.WakeRequest{ThreadID: threadID, Lineage: sessionID, Always: true})
	return woken, err
}

// listWakeCandidates lists the sleeping handoffs a wake-up may take: those of
// the thread, or, for a lineage, those of its session and successors.
func (s *Service) listWakeCandidates(ctx context.Context, req orchestrationapp.WakeRequest) ([]int64, error) {
	if req.Lineage != 0 {
		return s.stores.WarmHibernate.ListHibernatedHandoffIDsForSessionLine(ctx, req.ThreadID, req.Lineage)
	}
	return s.stores.WarmHibernate.ListHibernatedHandoffIDsForThread(ctx, req.ThreadID, req.Exclude)
}

// wakeThreadNow wakes what req asks for in its thread and returns the sessions
// left asleep. What fails on a read or a write is queued for a retry; the first
// error is returned.
func (s *Service) wakeThreadNow(ctx context.Context, req orchestrationapp.WakeRequest) (int, []domain.SleepingSession, error) {
	failedAt := s.clock.Now().UTC()
	ids, err := s.listWakeCandidates(ctx, req)
	if err != nil {
		s.launches.DeferWake(wakeKeyOf(req), failedAt, req)
		return 0, nil, err
	}
	woken, asleep, err := s.wakeListed(ctx, ids, req, failedAt)
	return woken, asleep, err
}

func (s *Service) wakeListed(ctx context.Context, ids []int64, req orchestrationapp.WakeRequest, failedAt time.Time) (int, []domain.SleepingSession, error) {
	var (
		woken    int
		asleep   []domain.SleepingSession
		firstErr error
	)
	for _, id := range ids {
		ok, who, wakeErr := s.wakeIfAsked(ctx, id, req, failedAt)
		switch {
		case wakeErr != nil:
			s.deferredLogger().Warn("warm hibernation wake refused or failed",
				slog.Int64("handoff_id", id),
				slog.Int64("thread_id", req.ThreadID),
				slog.String("error", wakeErr.Error()),
			)
			if firstErr == nil {
				firstErr = wakeErr
			}
		case ok:
			woken++
		case who != nil:
			asleep = append(asleep, *who)
		}
	}
	return woken, asleep, firstErr
}

// wakeIfAsked wakes one handoff when req asks for it, else returns who stays
// asleep. It queues the handoff when a read or a write failed, and takes it off
// the list once settled.
func (s *Service) wakeIfAsked(ctx context.Context, handoffID int64, req orchestrationapp.WakeRequest, failedAt time.Time) (bool, *domain.SleepingSession, error) {
	woken, asleep, err := s.wakeAddressed(ctx, handoffID, req)
	switch {
	case err != nil && orchestrationapp.RetriableWake(err):
		one := req
		one.HandoffID = handoffID
		s.launches.DeferWake(handoffWakeKey(handoffID), failedAt, one)
	case asleep == nil:
		s.launches.DropDeferredWake(handoffWakeKey(handoffID))
	}
	return woken, asleep, err
}

func (s *Service) wakeAddressed(ctx context.Context, handoffID int64, req orchestrationapp.WakeRequest) (bool, *domain.SleepingSession, error) {
	if !req.Always {
		h, err := s.stores.HandoffCore.GetHandoffByID(ctx, handoffID)
		if err != nil {
			return false, nil, err
		}
		sess, err := s.sessions.GetSessionByID(ctx, h.SessionID)
		if err != nil {
			return false, nil, err
		}
		who := domain.SleepingSession{
			SessionID:   h.SessionID,
			AgentID:     h.AgentID,
			AgentName:   sess.AgentName,
			MachineName: sess.MachineName,
			Code:        sess.Code,
		}
		if !slices.ContainsFunc(req.Messages, func(m orchestrationapp.WokenMessage) bool {
			return domain.MessageWakesHibernatedSession(false, m.Msg, who, m.ReplyParent)
		}) {
			return false, &who, nil
		}
	}
	woken, err := s.wakeHibernatedHandoff(ctx, handoffID, req.ThreadID)
	return woken, nil, err
}

// RetryWake runs a queued wake-up again. The claim of the handoff lets it wake
// only once. A failure worth another try is returned, which keeps the entry.
func (s *Service) RetryWake(ctx context.Context, req orchestrationapp.WakeRequest, failedAt time.Time) error {
	// The list again: the thread may have been closed or left since the failure.
	ids, err := s.listWakeCandidates(ctx, req)
	if err != nil {
		return err
	}
	if req.HandoffID != 0 {
		if !slices.Contains(ids, req.HandoffID) {
			return nil
		}
		_, _, err := s.wakeAddressed(ctx, req.HandoffID, req)
		return retriableOrNil(err)
	}
	// A session put to sleep after the failure was not asked for by it.
	var older []int64
	for _, id := range ids {
		h, err := s.stores.HandoffCore.GetHandoffByID(ctx, id)
		if err != nil && orchestrationapp.RetriableWake(err) {
			return err
		}
		if err == nil && !h.RequestedAt.After(failedAt) {
			older = append(older, id)
		}
	}
	// Each handoff that fails again is queued on its own.
	_, _, _ = s.wakeListed(ctx, older, req, failedAt)
	return nil
}

func retriableOrNil(err error) error {
	if err != nil && orchestrationapp.RetriableWake(err) {
		return err
	}
	return nil
}
