package handoff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	launchapp "odea/server/internal/app/launch"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const autoHandoffOwnerLockTTL = 30 * time.Second

func (s *Service) ownerQueueMutex(ownerUserID int64) *sync.Mutex {
	s.autoQueueMu.Lock()
	defer s.autoQueueMu.Unlock()
	if s.autoOwnerLocks == nil {
		s.autoOwnerLocks = make(map[int64]*sync.Mutex)
	}
	mu := s.autoOwnerLocks[ownerUserID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.autoOwnerLocks[ownerUserID] = mu
	}
	return mu
}

func (s *Service) withAutoHandoffOwnerLock(ctx context.Context, ownerUserID int64, fn func(context.Context) error) (bool, error) {
	mu := s.ownerQueueMutex(ownerUserID)
	mu.Lock()
	defer mu.Unlock()

	if s.autoLocks != nil {
		lease, acquired, err := s.autoLocks.TryLock(ctx, fmt.Sprintf("auto_handoff_owner:%d", ownerUserID), autoHandoffOwnerLockTTL)
		if err != nil {
			return false, err
		}
		if !acquired {
			return false, nil
		}
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if relErr := lease.Release(releaseCtx); relErr != nil {
				s.deferredLogger().Warn("release auto handoff owner lock failed",
					slog.Int64("owner_user_id", ownerUserID), slog.String("error", relErr.Error()))
			}
		}()
	}
	return true, fn(ctx)
}

func (s *Service) triggerOrQueueAutoHandoff(
	ctx context.Context,
	actor domain.Actor,
	it runtimeapp.ConnectorSessionMetricInput,
	guard domain.AutoHandoffGuard,
	effectiveThreshold int,
	now time.Time,
) bool {
	if s.stores.AutoHandoffQueue == nil {
		if domain.AutoHandoffPaceWaits(guard.LastOwnerAutoAt, now) || s.isAutoHandoffOwnerRateLimited(ctx, guard.OwnerUserID, now) {
			s.logAutoHandoffPaceWait(it.SessionID, guard.OwnerUserID)
			return false
		}
		launched, _ := s.launchAutoHandoff(ctx, actor, it.SessionID, *it.ContextUsed, effectiveThreshold, it.ContextMax, guard.OwnerUserID, now)
		return launched
	}

	var triggered bool
	acquired, lockErr := s.withAutoHandoffOwnerLock(ctx, guard.OwnerUserID, func(lockCtx context.Context) error {
		paceWaits := domain.AutoHandoffPaceWaits(guard.LastOwnerAutoAt, now) || s.isAutoHandoffOwnerRateLimited(lockCtx, guard.OwnerUserID, now)
		queued, qErr := s.stores.AutoHandoffQueue.ListAutoHandoffQueueByOwner(lockCtx, guard.OwnerUserID)
		if qErr != nil {
			s.deferredLogger().Warn("list auto handoff queue failed",
				slog.Int64("owner_user_id", guard.OwnerUserID), slog.String("error", qErr.Error()))
			return nil
		}
		if paceWaits {
			s.enqueueAutoHandoffSession(lockCtx, it.SessionID, guard.OwnerUserID, now)
			s.logAutoHandoffPaceWait(it.SessionID, guard.OwnerUserID)
			return nil
		}
		if len(queued) == 0 {
			launched, _ := s.launchAutoHandoff(lockCtx, actor, it.SessionID, *it.ContextUsed, effectiveThreshold, it.ContextMax, guard.OwnerUserID, now)
			triggered = launched
			return nil
		}
		if queued[0].SessionID != it.SessionID {
			s.enqueueAutoHandoffSession(lockCtx, it.SessionID, guard.OwnerUserID, now)
		}
		launchedID, dErr := s.drainOwnerAutoHandoffQueueLocked(lockCtx, guard.OwnerUserID, now)
		if dErr != nil {
			s.deferredLogger().Warn("drain auto handoff queue on metric failed",
				slog.Int64("owner_user_id", guard.OwnerUserID), slog.String("error", dErr.Error()))
			return nil
		}
		triggered = launchedID == it.SessionID
		return nil
	})
	if lockErr != nil {
		s.deferredLogger().Warn("acquire auto handoff owner lock failed, queueing session",
			slog.Int64("session_id", it.SessionID), slog.Int64("owner_user_id", guard.OwnerUserID), slog.String("error", lockErr.Error()))
		s.enqueueAutoHandoffSession(ctx, it.SessionID, guard.OwnerUserID, now)
		return false
	}
	if !acquired {
		s.enqueueAutoHandoffSession(ctx, it.SessionID, guard.OwnerUserID, now)
		return false
	}
	return triggered
}

func (s *Service) enqueueAutoHandoffSession(ctx context.Context, sessionID, ownerUserID int64, now time.Time) {
	inserted, err := s.stores.AutoHandoffQueue.EnqueueAutoHandoff(ctx, sessionID, ownerUserID, now)
	if err != nil {
		s.deferredLogger().Warn("enqueue auto handoff failed",
			slog.Int64("session_id", sessionID), slog.Int64("owner_user_id", ownerUserID), slog.String("error", err.Error()))
		return
	}
	if inserted {
		s.deferredLogger().Info("automatic handoff queued in owner pace queue",
			slog.Int64("session_id", sessionID), slog.Int64("owner_user_id", ownerUserID))
	}
}

func (s *Service) logAutoHandoffPaceWait(sessionID, ownerUserID int64) {
	s.deferredLogger().Info("automatic handoff waits for the owner's pace",
		slog.Int64("session_id", sessionID), slog.Int64("owner_user_id", ownerUserID),
		slog.Duration("pace_interval", domain.AutoHandoffPaceInterval))
}

func (s *Service) launchAutoHandoff(
	ctx context.Context,
	actor domain.Actor,
	sessionID int64,
	ctxUsed, thresh int,
	contextMax *int,
	ownerUserID int64,
	now time.Time,
) (launched, dropFromQueue bool) {
	sess, sErr := s.sessions.GetSessionByID(ctx, sessionID)
	if sErr != nil {
		if errors.Is(sErr, domain.ErrNotFound) {
			return false, true
		}
		s.deferredLogger().Warn("read session for auto handoff failed",
			slog.Int64("session_id", sessionID), slog.String("error", sErr.Error()))
		return false, false
	}
	if sess.EndedAt != nil {
		return false, true
	}
	if _, marksErr := s.accounts.ProjectMarksOfSession(ctx, sess); marksErr != nil {
		if errors.Is(marksErr, domain.ErrUnavailable) {
			s.deferredLogger().Warn("read project marks for auto handoff failed",
				slog.Int64("session_id", sessionID), slog.String("error", marksErr.Error()))
			return false, false
		}
		s.recordAutoHandoffRefusal(ctx, sessionID, now)
		return false, true
	}
	_, hErr := s.RequestHandoff(ctx, actor, sessionID, RequestHandoffInput{
		Reason:           fmt.Sprintf("Automatic handoff: context reached %d tokens (threshold %d).", ctxUsed, thresh),
		TriggerKind:      "auto",
		TriggerContext:   &ctxUsed,
		TriggerThreshold: &thresh,
	})
	if hErr == nil {
		if s.ephemeral != nil {
			cooldownKey := fmt.Sprintf("auto_handoff_cooldown:%d", sessionID)
			_ = s.ephemeral.SetKV(ctx, cooldownKey, []byte(now.Format(time.RFC3339)), time.Hour)
		}
		s.recordAutoHandoffOwnerTrigger(ctx, ownerUserID, now)
		return true, false
	}
	s.logAutoHandoffFailure(sess, ctxUsed, thresh, contextMax, hErr)
	if errors.Is(hErr, domain.ErrUnavailable) {
		return false, false
	}
	s.recordAutoHandoffLaunchRefusal(ctx, sess, hErr, now)
	s.recordAutoHandoffRefusalForError(ctx, sessionID, &ctxUsed, &thresh, hErr, now)
	return false, true
}

func (s *Service) DrainAutoHandoffQueue(ctx context.Context) (int, error) {
	if s == nil || s.stores.AutoHandoffQueue == nil {
		return 0, nil
	}
	entries, err := s.stores.AutoHandoffQueue.ListAutoHandoffQueue(ctx)
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	var (
		ownerIDs []int64
		seen     = make(map[int64]bool)
	)
	for _, e := range entries {
		if !seen[e.OwnerUserID] {
			seen[e.OwnerUserID] = true
			ownerIDs = append(ownerIDs, e.OwnerUserID)
		}
	}

	launchedTotal := 0
	for _, ownerID := range ownerIDs {
		var launchedID int64
		acquired, lockErr := s.withAutoHandoffOwnerLock(ctx, ownerID, func(lockCtx context.Context) error {
			var dErr error
			launchedID, dErr = s.drainOwnerAutoHandoffQueueLocked(lockCtx, ownerID, now)
			return dErr
		})
		if lockErr != nil {
			s.deferredLogger().Warn("drain auto handoff queue for owner failed",
				slog.Int64("owner_user_id", ownerID), slog.String("error", lockErr.Error()))
			continue
		}
		if acquired && launchedID > 0 {
			launchedTotal++
		}
	}
	return launchedTotal, nil
}

func (s *Service) drainOwnerAutoHandoffQueueLocked(ctx context.Context, ownerID int64, now time.Time) (int64, error) {
	if s.isAutoHandoffOwnerRateLimited(ctx, ownerID, now) {
		return 0, nil
	}
	lastOwnerAutoAt, err := s.stores.AutoHandoffQueue.GetOwnerLastAutoHandoffAt(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	if domain.AutoHandoffPaceWaits(lastOwnerAutoAt, now) {
		return 0, nil
	}
	entries, err := s.stores.AutoHandoffQueue.ListAutoHandoffQueueByOwner(ctx, ownerID)
	if err != nil || len(entries) == 0 {
		return 0, err
	}
	autoCfg, err := s.autoSuccessorConfigForQueue(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	measuresBySession, presences, err := s.loadAutoHandoffQueueContext(ctx, entries)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		launchedID, advance, err := s.processQueuedAutoHandoffEntry(ctx, ownerID, autoCfg, measuresBySession, presences, entry, now)
		if err != nil {
			return launchedID, err
		}
		if launchedID > 0 {
			return launchedID, nil
		}
		if !advance {
			return 0, nil
		}
	}
	return 0, nil
}

func (s *Service) loadAutoHandoffQueueContext(
	ctx context.Context,
	entries []domain.AutoHandoffQueueEntry,
) (map[int64]domain.SessionMeasure, map[int64]ports.SessionPresence, error) {
	sessionIDs := make([]int64, len(entries))
	for i, e := range entries {
		sessionIDs[i] = e.SessionID
	}
	measuresList, err := s.stores.ConnectorTelemetry.ListSessionMeasures(ctx, sessionIDs)
	if err != nil {
		return nil, nil, err
	}
	measuresBySession := make(map[int64]domain.SessionMeasure, len(measuresList))
	for _, m := range measuresList {
		measuresBySession[m.SessionID] = m
	}
	var presences map[int64]ports.SessionPresence
	if s.ephemeral != nil {
		presences, err = s.ephemeral.GetPresences(ctx, sessionIDs)
		if err != nil {
			return nil, nil, err
		}
	}
	return measuresBySession, presences, nil
}

func (s *Service) processQueuedAutoHandoffEntry(
	ctx context.Context,
	ownerID int64,
	autoCfg domain.UserAutoSuccessorConfig,
	measuresBySession map[int64]domain.SessionMeasure,
	presences map[int64]ports.SessionPresence,
	entry domain.AutoHandoffQueueEntry,
	now time.Time,
) (launchedID int64, advance bool, err error) {
	if s.stores.HandoffCore != nil {
		h, hErr := s.stores.HandoffCore.GetActiveHandoffBySession(ctx, entry.SessionID)
		if hErr == nil && h.State == domain.HandoffStateNote && h.DepositedAt != nil {
			launched, drop, lErr := s.tryLaunchQueuedDepositedHandoff(ctx, ownerID, h, now)
			if errors.Is(lErr, domain.ErrOutsideLevels) {
				return 0, true, nil
			}
			if lErr != nil {
				return 0, false, lErr
			}
			if launched {
				if dErr := s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(ctx, []int64{entry.SessionID}); dErr != nil {
					return entry.SessionID, false, dErr
				}
				return entry.SessionID, false, nil
			}
			if drop {
				if dErr := s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(ctx, []int64{entry.SessionID}); dErr != nil {
					return 0, false, dErr
				}
				return 0, true, nil
			}
			return 0, false, nil
		}
		if hErr != nil && !errors.Is(hErr, domain.ErrNotFound) {
			return 0, false, hErr
		}
	}
	eval, ctxMax, ok := evaluateQueuedSessionMetric(autoCfg, measuresBySession, presences, entry.SessionID)
	if !ok {
		if dErr := s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(ctx, []int64{entry.SessionID}); dErr != nil {
			return 0, false, dErr
		}
		s.deferredLogger().Info("queued automatic handoff skipped",
			slog.Int64("session_id", entry.SessionID), slog.Int64("owner_user_id", ownerID),
			slog.String("reason", eval.SkipReason))
		return 0, true, nil
	}
	launched, drop, err := s.tryLaunchQueuedAutoHandoff(ctx, entry.SessionID, ownerID, measuresBySession[entry.SessionID], ctxMax, eval.EffectiveThreshold, now)
	if err != nil {
		return 0, false, err
	}
	if launched {
		if dErr := s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(ctx, []int64{entry.SessionID}); dErr != nil {
			return entry.SessionID, false, dErr
		}
		return entry.SessionID, false, nil
	}
	if drop {
		if dErr := s.stores.AutoHandoffQueue.DequeueAutoHandoffsBatch(ctx, []int64{entry.SessionID}); dErr != nil {
			return 0, false, dErr
		}
		return 0, true, nil
	}
	return 0, false, nil
}

func evaluateQueuedSessionMetric(
	autoCfg domain.UserAutoSuccessorConfig,
	measuresBySession map[int64]domain.SessionMeasure,
	presences map[int64]ports.SessionPresence,
	sessionID int64,
) (domain.AutoHandoffTriggerEval, *int, bool) {
	if !autoCfg.Enabled {
		return domain.AutoHandoffTriggerEval{SkipReason: "disabled"}, nil, false
	}
	m, hasMeasure := measuresBySession[sessionID]
	if !hasMeasure {
		return domain.AutoHandoffTriggerEval{SkipReason: "no_measure"}, nil, false
	}
	model := ""
	if m.Model != nil {
		model = *m.Model
	}
	ctxMax, _, _, _ := runtimeapp.ResolveConnectorContextMax(model, m.ContextMax)
	nature := ""
	if m.Nature != nil {
		nature = *m.Nature
	}
	mState := ""
	if m.State != nil {
		mState = *m.State
	}
	inTurn := false
	if pres, ok := presences[sessionID]; ok {
		inTurn = domain.SessionPresenceIsInTurn(pres.InTurn, pres.ActivityState, pres.PulseState)
	}
	eval := domain.EvaluateAutoHandoffTrigger(domain.AutoHandoffTriggerInput{
		Enabled:         autoCfg.Enabled,
		GlobalThreshold: autoCfg.Threshold,
		ContextUsed:     m.ContextUsed,
		ContextMax:      ctxMax,
		Nature:          nature,
		MetricState:     mState,
		InTurn:          inTurn,
	})
	return eval, ctxMax, eval.Eligible
}

func (s *Service) tryLaunchQueuedAutoHandoff(
	ctx context.Context,
	sessionID, ownerID int64,
	m domain.SessionMeasure,
	ctxMax *int,
	effectiveThreshold int,
	now time.Time,
) (launched, drop bool, err error) {
	guard, gErr := s.stores.HandoffRelay.GetSessionAutoHandoffGuard(ctx, sessionID)
	if errors.Is(gErr, domain.ErrNotFound) {
		return false, true, nil
	}
	if gErr != nil {
		return false, false, gErr
	}
	if domain.AutoHandoffPaceWaits(guard.LastOwnerAutoAt, now) {
		return false, false, nil
	}
	if s.autoHandoffSessionBlocked(ctx, sessionID, guard, now) {
		s.deferredLogger().Info("queued automatic handoff skipped",
			slog.Int64("session_id", sessionID), slog.Int64("owner_user_id", ownerID),
			slog.String("reason", "session_blocked"))
		return false, true, nil
	}
	sess, sErr := s.sessions.GetSessionByID(ctx, sessionID)
	if errors.Is(sErr, domain.ErrNotFound) {
		return false, true, nil
	}
	if sErr != nil {
		return false, false, sErr
	}
	if sess.EndedAt != nil {
		s.deferredLogger().Info("queued automatic handoff skipped",
			slog.Int64("session_id", sessionID), slog.Int64("owner_user_id", ownerID),
			slog.String("reason", "session_ended"))
		return false, true, nil
	}
	actor := domain.Actor{
		Kind:        domain.ActorMachine,
		UserID:      sess.OwnerUserID,
		MachineID:   sess.MachineID,
		MachineName: sess.MachineName,
	}
	ok, dropFromQueue := s.launchAutoHandoff(ctx, actor, sessionID, *m.ContextUsed, effectiveThreshold, ctxMax, ownerID, now)
	return ok, dropFromQueue, nil
}

func (s *Service) tryLaunchQueuedDepositedHandoff(
	ctx context.Context,
	ownerID int64,
	h domain.Handoff,
	now time.Time,
) (launched, drop bool, err error) {
	sess, sErr := s.sessions.GetSessionByID(ctx, h.SessionID)
	if errors.Is(sErr, domain.ErrNotFound) {
		return false, true, nil
	}
	if sErr != nil {
		return false, false, sErr
	}
	if sess.EndedAt != nil && !domain.HandoffSurvivesSessionEnd(sess.EndReason) {
		if s.stores.Handoffs != nil {
			if _, cErr := s.stores.Handoffs.SilentlyCancelPendingHandoffNotes(ctx, sess.ID, domain.HandoffAbandonSessionEnded, "session ended before queued launch", now); cErr != nil {
				return false, false, cErr
			}
		}
		return false, true, nil
	}
	if dropped, err := s.cancelIfReplaced(ctx, sess.ID, now); err != nil || dropped {
		return false, dropped, err
	}
	actor := domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      sess.OwnerUserID,
		AgentID:     sess.AgentID,
		SessionID:   sess.ID,
		MachineID:   sess.MachineID,
		MachineName: sess.MachineName,
	}
	if h.RequesterKind == domain.RequesterKindHuman {
		actor.Kind = domain.ActorOperator
	}
	prep, launchParams, dropPrep, prepErr := s.prepareQueuedDepositedLaunch(ctx, actor, sess, h, now)
	if errors.Is(prepErr, domain.ErrOutsideLevels) {
		s.signalLongWait(ctx, sess, h, domain.HandoffWaitCauseOf(prepErr), now)
		return false, false, prepErr
	}
	if prepErr != nil {
		return false, dropPrep, nil
	}
	updatedHandoff, launchAction, stageLines, txErr := s.launchQueuedDepositedHandoffTx(ctx, actor, sess, h, prep, launchParams, now)
	if txErr != nil {
		if errors.Is(txErr, domain.ErrUnavailable) {
			return false, false, nil
		}
		return false, false, txErr
	}
	if s.ephemeral != nil {
		cooldownKey := fmt.Sprintf("auto_handoff_cooldown:%d", sess.ID)
		_ = s.ephemeral.SetKV(ctx, cooldownKey, []byte(now.Format(time.RFC3339)), time.Hour)
	}
	s.recordAutoHandoffOwnerTrigger(ctx, ownerID, now)
	s.publishHandoffStageLines(ctx, updatedHandoff.ID, stageLines, now)
	shared.PublishMachineWake(ctx, s.bus, s.clock, sess.MachineID, domain.LiveActionRequested{
		ActionID:  launchAction.ID,
		HandoffID: updatedHandoff.ID,
		Type:      launchAction.Type,
	})
	return true, false, nil
}

func (s *Service) prepareQueuedDepositedLaunch(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	h domain.Handoff,
	now time.Time,
) (preparedHandoff, handoffDepositLaunchParams, bool, error) {
	handoffParams := readHandoffParameters(h.Parameters)
	prep, prepErr := s.prepareHandoffDepositLaunch(ctx, actor, sess, h, handoffParams)
	if prepErr != nil {
		if stopsPreparation(prepErr) {
			return preparedHandoff{}, handoffDepositLaunchParams{}, false, prepErr
		}
		ctxUsed, thresh := 0, 0
		if h.TriggerContext != nil {
			ctxUsed = *h.TriggerContext
		}
		if h.TriggerThreshold != nil {
			thresh = *h.TriggerThreshold
		}
		s.logAutoHandoffFailure(sess, ctxUsed, thresh, nil, prepErr)
		if s.stores.Handoffs != nil {
			if _, abErr := s.stores.Handoffs.AbandonHandoff(ctx, h.ID, domain.HandoffAbandonLaunchFailed, prepErr.Error(), now); abErr != nil {
				s.deferredLogger().Warn("abandon queued handoff failed", "handoff_id", h.ID, "error", abErr)
				return preparedHandoff{}, handoffDepositLaunchParams{}, false, errors.Join(prepErr, abErr)
			}
		}
		return preparedHandoff{}, handoffDepositLaunchParams{}, true, prepErr
	}
	launchParams, bErr := s.buildHandoffDepositParams(ctx, actor, sess, h, prep, handoffParams, h.HandoffNote, now)
	if bErr != nil {
		if errors.Is(bErr, domain.ErrUnavailable) {
			return preparedHandoff{}, handoffDepositLaunchParams{}, false, domain.ErrUnavailable
		}
		return preparedHandoff{}, handoffDepositLaunchParams{}, true, bErr
	}
	return prep, launchParams, false, nil
}

func (s *Service) launchQueuedDepositedHandoffTx(
	ctx context.Context,
	actor domain.Actor,
	sess domain.SessionDetail,
	h domain.Handoff,
	prep preparedHandoff,
	launchParams handoffDepositLaunchParams,
	now time.Time,
) (domain.Handoff, domain.Action, []domain.HandoffTransferredThread, error) {
	var (
		updatedHandoff domain.Handoff
		launchAction   domain.Action
		stageLines     []domain.HandoffTransferredThread
	)
	txErr := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		launchAction, err = s.stores.Launches.CreateAction(txCtx, domain.Action{
			Type:                 domain.ActionTypeSessionSpawn,
			TargetInstallationID: launchParams.targetInstID,
			TargetToolAccountID:  launchParams.targetAccountID,
			RequesterKind:        launchapp.RequesterKindOf(actor),
			RequesterAgentID:     launchParams.reqAgentID,
			RequesterSessionID:   launchParams.reqSessionID,
			RequesterHandle:      launchParams.handle,
			OriginThreadID:       launchParams.originThreadID,
			Depth:                prep.Depth,
			State:                domain.ActionStateRequested,
			Parameters:           launchParams.paramsJSON,
			RequestedAt:          now,
		})
		if err != nil {
			return err
		}
		updatedHandoff, err = s.stores.HandoffRelay.UpdateHandoffNoteAndLaunch(txCtx, h.ID, h.HandoffNote, launchAction.ID, now)
		if err != nil {
			return err
		}
		stageLines, err = s.postHandoffLaunchRequestedLinesTx(txCtx, updatedHandoff, sess, launchAction.ID, now)
		return err
	})
	return updatedHandoff, launchAction, stageLines, txErr
}
