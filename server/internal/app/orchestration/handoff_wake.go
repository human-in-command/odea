package orchestration

// Which hibernated handoffs wake, and the retry of a wake-up that could not
// read or write.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"odea/server/internal/domain"
)

// wokenByMessage is one message that may wake a sleeping session.
type wokenByMessage struct {
	msg         domain.Message
	replyParent *int64
}

// wakeRequest asks for hibernated handoffs of a thread to wake: all of them
// when always is set, else those one of the messages addresses. handoffID
// narrows a retry to one handoff; 0 means the whole thread. lineage, when set,
// narrows the list to the session and the successors it relayed to: an
// automatic answer wakes that line only.
type wakeRequest struct {
	threadID  int64
	handoffID int64
	lineage   int64
	exclude   *int64
	always    bool
	messages  []wokenByMessage
}

// merge keeps what both requests ask for. Two requests of different lineages
// merge into a thread-wide one: a retry of one handoff is narrowed by its id.
func (w wakeRequest) merge(next wakeRequest) wakeRequest {
	out := next
	out.always = w.always || next.always
	out.messages = append(slices.Clone(w.messages), next.messages...)
	if extra := len(out.messages) - domain.DeferredRetryMessages; extra > 0 {
		out.messages = out.messages[extra:]
	}
	if w.exclude == nil || next.exclude == nil || *w.exclude != *next.exclude {
		out.exclude = nil
	}
	if w.lineage != next.lineage {
		out.lineage = 0
	}
	return out
}

func threadWakeKey(threadID int64) string { return fmt.Sprintf("wake:thread:%d", threadID) }

func lineWakeKey(threadID, sessionID int64) string {
	return fmt.Sprintf("wake:line:%d:%d", threadID, sessionID)
}

// wakeKeyOf is the retry key of a list-level wake-up: one per thread, and one
// per lineage, so that a retry of a lineage never widens to the thread.
func wakeKeyOf(req wakeRequest) string {
	if req.lineage != 0 {
		return lineWakeKey(req.threadID, req.lineage)
	}
	return threadWakeKey(req.threadID)
}

func handoffWakeKey(handoffID int64) string { return fmt.Sprintf("wake:handoff:%d", handoffID) }

// retriableWake reports whether a wake-up failed on a read or a write. A
// refusal, or nothing to launch on, is an answer and is not retried.
func retriableWake(err error) bool {
	return errors.Is(domain.ReadFailed(err), domain.ErrUnavailable)
}

// WakeHibernatedHandoffsForThread atomically wakes all hibernated handoffs
// participating in threadID (excluding excludeSessionID). ClaimHibernatedHandoffForLaunch
// moves the handoff row out of hibernated under a conditional update so concurrent
// messages never double-launch; a failed or refused launch rolls the claim back
// and keeps the handoff hibernated for a later wake.
func (s *Service) WakeHibernatedHandoffsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) (int, error) {
	if threadID <= 0 {
		return 0, nil
	}
	woken, _, err := s.wakeThreadNow(ctx, wakeRequest{threadID: threadID, exclude: excludeSessionID, always: true})
	return woken, err
}

// WakeHibernatedHandoffsForMessage wakes the hibernated handoffs of a thread
// after a message. A human message wakes all of them. An agent message wakes
// only the sessions it addresses or answers (domain.MessageWakesHibernatedSession).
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
	req := wakeRequest{threadID: threadID, exclude: excludeSessionID, always: humanAuthor}
	if !humanAuthor {
		req.messages = []wokenByMessage{{msg: msg, replyParent: replyParentSession}}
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
	woken, _, err := s.wakeThreadNow(ctx, wakeRequest{threadID: threadID, lineage: sessionID, always: true})
	return woken, err
}

// listWakeCandidates lists the sleeping handoffs a wake-up may take: those of
// the thread, or, for a lineage, those of its session and successors.
func (s *Service) listWakeCandidates(ctx context.Context, req wakeRequest) ([]int64, error) {
	if req.lineage != 0 {
		return s.stores.WarmHibernate.ListHibernatedHandoffIDsForSessionLine(ctx, req.threadID, req.lineage)
	}
	return s.stores.WarmHibernate.ListHibernatedHandoffIDsForThread(ctx, req.threadID, req.exclude)
}

// wakeThreadNow wakes what req asks for in its thread and returns the sessions
// left asleep. What fails on a read or a write is queued for a retry; the first
// error is returned.
func (s *Service) wakeThreadNow(ctx context.Context, req wakeRequest) (int, []domain.SleepingSession, error) {
	failedAt := s.clock.Now().UTC()
	ids, err := s.listWakeCandidates(ctx, req)
	if err != nil {
		s.deferRetry(wakeKeyOf(req), deferredEntry{failedAt: failedAt, wake: &req})
		return 0, nil, err
	}
	woken, asleep, err := s.wakeListed(ctx, ids, req, failedAt)
	return woken, asleep, err
}

// wakeListed wakes each listed handoff in turn.
func (s *Service) wakeListed(ctx context.Context, ids []int64, req wakeRequest, failedAt time.Time) (int, []domain.SleepingSession, error) {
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
				slog.Int64("thread_id", req.threadID),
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
func (s *Service) wakeIfAsked(ctx context.Context, handoffID int64, req wakeRequest, failedAt time.Time) (bool, *domain.SleepingSession, error) {
	woken, asleep, err := s.wakeAddressed(ctx, handoffID, req)
	switch {
	case err != nil && retriableWake(err):
		one := req
		one.handoffID = handoffID
		s.deferRetry(handoffWakeKey(handoffID), deferredEntry{failedAt: failedAt, wake: &one})
	case asleep == nil:
		s.deferred.remove(handoffWakeKey(handoffID))
	}
	return woken, asleep, err
}

func (s *Service) wakeAddressed(ctx context.Context, handoffID int64, req wakeRequest) (bool, *domain.SleepingSession, error) {
	if !req.always {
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
		if !slices.ContainsFunc(req.messages, func(m wokenByMessage) bool {
			return domain.MessageWakesHibernatedSession(false, m.msg, who, m.replyParent)
		}) {
			return false, &who, nil
		}
	}
	woken, err := s.wakeHibernatedHandoff(ctx, handoffID, req.threadID)
	return woken, nil, err
}

// retryWake runs a queued wake-up again. The claim of the handoff lets it wake
// only once. A failure worth another try is returned, which keeps the entry.
func (s *Service) retryWake(ctx context.Context, req wakeRequest, failedAt time.Time) error {
	// The list again: the thread may have been closed or left since the failure.
	ids, err := s.listWakeCandidates(ctx, req)
	if err != nil {
		return err
	}
	if req.handoffID != 0 {
		if !slices.Contains(ids, req.handoffID) {
			return nil
		}
		_, _, err := s.wakeAddressed(ctx, req.handoffID, req)
		return retriableOrNil(err)
	}
	// A session put to sleep after the failure was not asked for by it.
	var older []int64
	for _, id := range ids {
		h, err := s.stores.HandoffCore.GetHandoffByID(ctx, id)
		if err != nil && retriableWake(err) {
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
	if err != nil && retriableWake(err) {
		return err
	}
	return nil
}
