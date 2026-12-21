package worker

// Worker ticks for sessions without a thread, silent launches and deck reading.

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

// --- 5. End-Without-Thread Loop ---

// RunEndWithoutThreadTick tracks spawned sessions that have no remaining open
// threads, open or asleep in a warm hibernation (#1020), warns once at the
// start of the grace period, and ends them once the grace period elapses.
func (s *Service) RunEndWithoutThreadTick(ctx context.Context) (int, error) {
	if s.cfg.EndWithoutThreadGrace <= 0 {
		return 0, nil
	}

	var (
		count         int
		threadEvents  []pendingThreadEvent
		machineEvents []pendingMachineEvent
	)
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "end_without_thread", lockKeyEndWithoutThread, func(lockCtx context.Context) error {
		// Clear persisted without_thread_warned_at for sessions that have regained an open thread.
		if err := s.stores.ThreadlessSessions.ClearWithoutThreadWarnedForActiveThreadSessions(lockCtx); err != nil {
			return err
		}
		candidates, err := s.stores.ThreadlessSessions.ListThreadlessSessions(lockCtx)
		if err != nil {
			return err
		}
		presences := s.threadlessCandidatePresences(lockCtx, candidates)
		for _, c := range candidates {
			delta, threadEvent, machineEvent, err := s.processThreadlessCandidate(lockCtx, c, presences[c.SessionID], now)
			if err != nil {
				return err
			}
			count += delta
			if threadEvent != nil {
				threadEvents = append(threadEvents, *threadEvent)
			}
			if machineEvent != nil {
				machineEvents = append(machineEvents, *machineEvent)
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, threadEvents, now)
	s.publishMachineEvents(ctx, machineEvents, now)
	return count, nil
}

// threadlessCandidatePresences loads ephemeral presences for the candidates.
func (s *Service) threadlessCandidatePresences(ctx context.Context, candidates []workerports.ThreadlessSession) map[int64]ports.SessionPresence {
	presences := make(map[int64]ports.SessionPresence)
	if s.ephemeral == nil || len(candidates) == 0 {
		return presences
	}
	ids := make([]int64, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.SessionID)
	}
	if pm, err := s.ephemeral.GetPresences(ctx, ids); err == nil {
		presences = pm
	}
	return presences
}

// processThreadlessCandidate warns or terminates one threadless candidate.
func (s *Service) processThreadlessCandidate(ctx context.Context, c workerports.ThreadlessSession, presence ports.SessionPresence, now time.Time) (int, *pendingThreadEvent, *pendingMachineEvent, error) {
	if c.HasOpenTerminate || c.HasActiveHandoff || c.IsLiaison {
		if c.WithoutThreadWarnedAt != nil {
			if err := s.stores.ThreadlessSessions.ClearSessionWithoutThreadWarnedAt(ctx, c.SessionID); err != nil {
				return 0, nil, nil, err
			}
		}
		return 0, nil, nil, nil
	}
	if threadlessCandidateAtWork(c, presence, now) {
		if err := s.clearThreadlessWarningIfWorking(ctx, c); err != nil {
			return 0, nil, nil, err
		}
		return 0, nil, nil, nil
	}
	label := fmt.Sprintf("%s@%s#%s", c.AgentName, c.MachineName, c.Code)
	if c.WithoutThreadWarnedAt == nil {
		// First calm observation without an open thread: persist timestamp and warn once.
		delta, event, err := s.warnThreadlessCandidate(ctx, c, label, now)
		if err != nil {
			return 0, nil, nil, err
		}
		return delta, event, nil, nil
	}
	if now.Sub(*c.WithoutThreadWarnedAt) < s.cfg.EndWithoutThreadGrace {
		return 0, nil, nil, nil
	}
	if c.Sleeping {
		// Grace elapsed on a sleeping session: end it through the orchestration
		// path, without a host action and without a breadcrumb (#1020).
		delta, err := s.endSleepingThreadlessCandidate(ctx, c, now)
		if err != nil {
			return 0, nil, nil, err
		}
		return delta, nil, nil, nil
	}
	// Grace elapsed: request session termination.
	event, err := s.requestThreadlessTermination(ctx, c, label, now)
	if err != nil {
		return 0, nil, nil, err
	}
	return 1, nil, event, nil
}

// threadlessCandidateAtWork reports whether a candidate is working in a turn.
func threadlessCandidateAtWork(c workerports.ThreadlessSession, presence ports.SessionPresence, now time.Time) bool {
	// Do not count a session that is currently working in a turn.
	// Warning breadcrumbs wake the session; ignore working activity within
	// the post-warning notice trail so the grace timer is not reset in a loop.
	inTurn := presence.InTurn != nil && *presence.InTurn
	actState := strings.ToLower(strings.TrimSpace(presence.ActivityState))
	switch actState {
	case "idle", "inactif":
		return false
	case "working", "travaille", "waiting", "attend":
		return true
	default:
		if inTurn {
			return true
		}
		return c.LastActivityAt != nil && now.Sub(*c.LastActivityAt) < domain.EndWithoutThreadActiveWindow
	}
}

// clearThreadlessWarningIfWorking clears the warning when a working
// candidate is outside the post-warning notice trail.
func (s *Service) clearThreadlessWarningIfWorking(ctx context.Context, c workerports.ThreadlessSession) error {
	if c.WithoutThreadWarnedAt != nil && !domain.NoticeTrail(c.LastActivityAt, *c.WithoutThreadWarnedAt, domain.EndWithoutThreadActiveWindow) {
		return s.stores.ThreadlessSessions.ClearSessionWithoutThreadWarnedAt(ctx, c.SessionID)
	}
	return nil
}

// warnThreadlessCandidate persists the first warning for a threadless session.
func (s *Service) warnThreadlessCandidate(ctx context.Context, c workerports.ThreadlessSession, label string, now time.Time) (int, *pendingThreadEvent, error) {
	graceMin := int(math.Round(s.cfg.EndWithoutThreadGrace.Minutes()))
	content := fmt.Sprintf("Session %s has no open thread left and will be terminated in %d min.", label, graceMin)
	warnEvent, evData, evErr := domain.EncodeEventFields(domain.EndWarnedEvent{Minutes: float64(graceMin), Session: label})
	if evErr != nil {
		return 0, nil, evErr
	}
	var marked bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		marked, txErr = s.stores.ThreadlessSessions.SetSessionWithoutThreadWarnedAt(txCtx, c.SessionID, now)
		if txErr != nil || !marked {
			return txErr
		}
		if c.LaunchOriginThreadID != nil {
			_, _, _ = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, *c.LaunchOriginThreadID, content, warnEvent, evData, nil, nil, now)
		}
		// A sleeping session has no process to receive the warning: no breadcrumb
		// goes to it, and the line stays in the thread's history (#1020).
		if !c.Sleeping {
			if _, txErr = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, c.AgentID, &c.SessionID, c.LaunchOriginThreadID, domain.BreadcrumbKindSignal, content, nil, now); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	if !marked {
		return 0, nil, nil
	}
	if c.LaunchOriginThreadID == nil {
		return 1, nil, nil
	}
	return 1, &pendingThreadEvent{
		ThreadID:  *c.LaunchOriginThreadID,
		EventType: "session.end_warned",
		Payload: map[string]any{
			"thread_id":  *c.LaunchOriginThreadID,
			"session_id": c.SessionID,
		},
	}, nil
}

// requestThreadlessTermination requests termination of a threadless session
// past its grace period.
func (s *Service) requestThreadlessTermination(ctx context.Context, c workerports.ThreadlessSession, label string, now time.Time) (*pendingMachineEvent, error) {
	var (
		parentActionID *int64
		spawnActPtr    *domain.Action
	)
	if spawnAct, spawnErr := s.stores.Actions.FindSpawnActionForSession(ctx, c.SessionID, c.MachineID, c.SessionKey); spawnErr == nil {
		pid := spawnAct.ID
		parentActionID = &pid
		spawnCopy := spawnAct
		spawnActPtr = &spawnCopy
	}
	params, err := shared.MarshalTerminateActionParams(shared.TerminatePayloadInput{
		MachineID:  c.MachineID,
		SessionID:  c.SessionID,
		Tool:       domain.InferSessionTool(c.Adapter, c.AgentType),
		SessionKey: c.SessionKey,
		Code:       c.Code,
		PID:        c.PID,
		CWD:        c.CWD,
		Reason:     "no open thread left",
		EndReason:  apiv3.SessionEndStopRequested,
		SpawnAct:   spawnActPtr,
	})
	if err != nil {
		return nil, err
	}
	var act domain.Action
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, domain.Action{
			Type:            domain.ActionTypeSessionTerminate,
			TargetSessionID: &c.SessionID,
			RequesterKind:   "operator",
			RequesterHandle: "Odea",
			OriginThreadID:  c.LaunchOriginThreadID,
			ParentActionID:  parentActionID,
			Depth:           1,
			State:           domain.ActionStateRequested,
			Parameters:      params,
			RequestedAt:     now,
		})
		if txErr != nil {
			return txErr
		}
		if txErr = s.stores.ThreadlessSessions.ClearSessionWithoutThreadWarnedAt(txCtx, c.SessionID); txErr != nil {
			return txErr
		}
		if c.LaunchOriginThreadID != nil {
			endEvent, evData, encErr := domain.EncodeEventFields(domain.EndRequestedEvent{
				Action:  act.ID,
				Actor:   domain.SystemEventActor(),
				Reason:  "no open thread left",
				Session: label,
			})
			if encErr != nil {
				return encErr
			}
			content := fmt.Sprintf("End requested for %s (no open thread left, action #%d).", label, act.ID)
			_, _, _ = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, *c.LaunchOriginThreadID, content, endEvent, evData, nil, nil, now)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pendingMachineEvent{
		MachineID: c.MachineID,
		EventType: "action.created",
		Payload: map[string]any{
			"action_id":  act.ID,
			"machine_id": c.MachineID,
			"type":       act.Type,
		},
	}, nil
}

// endSleepingThreadlessCandidate ends a sleeping candidate whose grace period
// elapsed. The sleep is abandoned through the orchestration path — the gesture
// the screen uses — so nothing is asked of a host and no breadcrumb goes to the
// session: no process runs. A wake-up that took the session first wins, and the
// candidate is left alone.
func (s *Service) endSleepingThreadlessCandidate(ctx context.Context, c workerports.ThreadlessSession, now time.Time) (int, error) {
	if s.warmHibernate == nil {
		s.logger.Warn("end-without-thread cannot end a sleeping session: no warm-hibernate orchestrator attached",
			slog.Int64("session_id", c.SessionID),
		)
		return 0, nil
	}
	moved, err := s.warmHibernate.EndSleepingSession(ctx, c.SessionID, "no open thread left", now)
	if err != nil {
		return 0, fmt.Errorf("end sleeping session %d without thread: %w", c.SessionID, err)
	}
	if !moved {
		return 0, nil
	}
	return 1, nil
}

// --- 6. Silent Launches Loop ---

// RunSilentLaunchTick detects completed spawn actions whose session failed to
// declare itself within SilentLaunchDelay and reports them once in the origin thread.
func (s *Service) RunSilentLaunchTick(ctx context.Context) (int, error) {
	var (
		count  int
		events []pendingThreadEvent
	)
	now := s.clock.Now().UTC()
	olderThan := now.Add(-s.cfg.SilentLaunchDelay)
	newerThan := now.Add(-s.cfg.SilentLaunchWindow)

	acquired, err := s.withTickLock(ctx, "silent_launch", lockKeySilentLaunch, func(lockCtx context.Context) error {
		launches, err := s.stores.SilentLaunches.ListSilentLaunches(lockCtx, olderThan, newerThan)
		if err != nil {
			return err
		}
		for _, sl := range launches {
			reported, err := s.reportSilentLaunch(lockCtx, sl, now)
			if err != nil {
				return err
			}
			if reported {
				count++
				if sl.OriginThreadID != nil {
					events = append(events, pendingThreadEvent{
						ThreadID:  *sl.OriginThreadID,
						EventType: "launch.silent",
						Payload: map[string]any{
							"thread_id": *sl.OriginThreadID,
							"action_id": sl.ActionID,
						},
					})
				}
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, events, now)
	return count, nil
}

// reportSilentLaunch marks one silent launch reported and posts it in the
// origin thread. It returns false when the launch was already reported.
func (s *Service) reportSilentLaunch(ctx context.Context, sl workerports.SilentLaunch, now time.Time) (bool, error) {
	var reported bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		ok, err := s.stores.SilentLaunches.MarkSilentLaunchReported(txCtx, sl.ActionID, now)
		if err != nil || !ok {
			return err
		}
		reported = true
		if sl.OriginThreadID == nil {
			return nil
		}
		delaySec := int(s.cfg.SilentLaunchDelay.Seconds())
		silent := delaySec
		doneEvent, evData, err := domain.EncodeEventFields(domain.LaunchDoneEvent{
			Action: sl.ActionID, Machine: sl.MachineName, SilentSeconds: &silent,
		})
		if err != nil {
			return err
		}
		content := fmt.Sprintf("Session spawned on %s (action #%d) did not declare itself within %d s.", sl.MachineName, sl.ActionID, delaySec)
		_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, *sl.OriginThreadID, content, doneEvent, evData, nil, nil, now)
		return err
	})
	if err != nil {
		return false, err
	}
	return reported, nil
}

// --- 7. Deck Reading Filings Loop ---

// deckFilingGroupKey groups pending filings by the session to tell.
type deckFilingGroupKey struct {
	UserID, AgentID, SessionID, ThreadID int64 // no session: nobody to tell
}

// RunDeckReadingTick tells the session that deposited a deck, or the one that took over
// from it, that the human filed it, once the undo grace period has elapsed. When neither
// is alive, nobody is told. The filings are marked as signalled either way.
func (s *Service) RunDeckReadingTick(ctx context.Context) (int, error) {
	var (
		count  int
		events []pendingThreadEvent
	)
	now := s.clock.Now().UTC()
	olderThan := now.Add(-s.cfg.FilingBreadcrumbDelay)

	acquired, err := s.withTickLock(ctx, "deck_reading", lockKeyDeckReading, func(lockCtx context.Context) error {
		filings, err := s.stores.DeckFilings.ListPendingFilings(lockCtx, olderThan)
		if err != nil {
			return err
		}
		if len(filings) == 0 {
			return nil
		}
		groups, order, err := s.groupPendingFilings(lockCtx, filings)
		if err != nil {
			return err
		}
		for _, k := range order {
			sentBreadcrumb, humanCount, first, err := s.processDeckFilingGroup(lockCtx, k, groups[k], now)
			if err != nil {
				return err
			}
			if sentBreadcrumb {
				count++
				events = append(events, pendingThreadEvent{
					ThreadID:  first.ThreadID,
					EventType: "deck.filed",
					Payload: map[string]any{
						"thread_id": first.ThreadID,
						"count":     humanCount,
					},
				})
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, events, now)
	return count, nil
}

// groupPendingFilings groups filings by the session to tell, resolving each
// created session through its done chain.
func (s *Service) groupPendingFilings(ctx context.Context, filings []workerports.PendingFiling) (map[deckFilingGroupKey][]workerports.PendingFiling, []deckFilingGroupKey, error) {
	targets := make(map[int64]domain.WakeTarget)
	groups := make(map[deckFilingGroupKey][]workerports.PendingFiling)
	var order []deckFilingGroupKey
	for _, f := range filings {
		k := deckFilingGroupKey{UserID: f.UserID, ThreadID: f.ThreadID}
		if f.CreatedSession != nil {
			target, known := targets[*f.CreatedSession]
			if !known {
				chain, err := s.stores.DeckFilings.DoneSessionChain(ctx, *f.CreatedSession)
				if err != nil {
					return nil, nil, err
				}
				target, _ = domain.SessionToTell(chain)
				targets[*f.CreatedSession] = target
			}
			if target.SessionID != nil {
				k.AgentID, k.SessionID = target.AgentID, *target.SessionID
			}
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], f)
	}
	return groups, order, nil
}

// processDeckFilingGroup signals one filing group and marks it signalled,
// returning whether a breadcrumb was sent and the group's first row.
func (s *Service) processDeckFilingGroup(ctx context.Context, k deckFilingGroupKey, rows []workerports.PendingFiling, now time.Time) (bool, int, workerports.PendingFiling, error) {
	deckIDs := make([]int64, 0, len(rows))
	var humanCount int
	for _, r := range rows {
		deckIDs = append(deckIDs, r.DeckID)
		if r.DeckAudience == "human" {
			humanCount++
		}
	}
	first := rows[0]
	var sentBreadcrumb bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if k.SessionID > 0 && humanCount > 0 && first.ThreadState == domain.ThreadStateOpen {
			line := domain.ThreadRefLine(fmt.Sprintf("%s filed %d document(s) in ", first.UserName, humanCount), first.ThreadSubject, first.ThreadID, ".")
			tid := first.ThreadID
			if _, err := s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, k.AgentID, &k.SessionID, &tid, domain.BreadcrumbKindSignal, line, nil, now); err != nil {
				return err
			}
			sentBreadcrumb = true
		}
		return s.stores.DeckFilings.MarkFilingsSignalled(txCtx, first.UserID, deckIDs, now)
	})
	if err != nil {
		return false, humanCount, first, err
	}
	return sentBreadcrumb, humanCount, first, nil
}
