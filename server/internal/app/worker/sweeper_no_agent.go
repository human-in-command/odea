package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// sweepThreadsWithoutAgent closes the open threads whose agents are all gone
// (domain.ShouldCloseForNoAgent). Each close, in one transaction, re-reads the
// thread's facts, ends its wake-ups, and writes one system line that names the
// wake-ups it cancelled: none is dropped silently.
func (s *Service) sweepThreadsWithoutAgent(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	candidates, err := s.stores.AgentlessThreads.ListThreadPresenceFacts(ctx, 0)
	if err != nil {
		return 0, nil, err
	}
	var (
		count  int
		events []pendingThreadEvent
	)
	for _, c := range candidates {
		if !domain.ShouldCloseForNoAgent(c.Facts, now, s.cfg.NoAgentCloseAfter) {
			continue
		}
		closed, err := s.closeThreadWithoutAgent(ctx, c.ThreadID, now)
		if err != nil {
			return count, events, err
		}
		if !closed {
			continue
		}
		count++
		events = append(events, pendingThreadEvent{
			ThreadID:  c.ThreadID,
			EventType: "thread." + domain.ThreadEventClosedNoAgent,
			Payload: map[string]any{
				"thread_id": c.ThreadID,
				"state":     domain.ThreadStateClosed,
				"reason":    domain.ThreadClosedReasonNoAgent,
			},
		})
	}
	return count, events, nil
}

func (s *Service) closeThreadWithoutAgent(ctx context.Context, threadID int64, now time.Time) (bool, error) {
	var closed bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		fresh, err := s.stores.AgentlessThreads.ListThreadPresenceFacts(txCtx, threadID)
		if err != nil || len(fresh) != 1 || !domain.ShouldCloseForNoAgent(fresh[0].Facts, now, s.cfg.NoAgentCloseAfter) {
			return err
		}
		ok, err := s.stores.AgentlessThreads.CloseThreadNoAgent(txCtx, threadID, now)
		if err != nil || !ok {
			return err
		}
		cancelled, err := s.stores.AgentlessThreads.StopThreadWakeups(txCtx, threadID, "thread_closed", now)
		if err != nil {
			return err
		}
		noAgentEvent, evData, err := domain.EncodeEventFields(noAgentCloseEvent(cancelled))
		if err != nil {
			return err
		}
		if _, _, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, threadID, domain.NoAgentCloseLine(cancelled), noAgentEvent, evData, nil, nil, now); err != nil {
			return err
		}
		closed = true
		return nil
	})
	return closed, err
}

func noAgentCloseEvent(cancelled []domain.CancelledWakeup) domain.ClosedNoAgentEvent {
	wakeups := make([]domain.CancelledWakeupItem, 0, len(cancelled))
	for _, w := range cancelled {
		wakeups = append(wakeups, domain.CancelledWakeupItem{Number: w.Number, Start: domain.WakeupStart(w.Body)})
	}
	return domain.ClosedNoAgentEvent{Reason: string(domain.ThreadClosedReasonNoAgent), Wakeups: wakeups}
}
