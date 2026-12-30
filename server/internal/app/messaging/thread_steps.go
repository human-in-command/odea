package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) ListThreadSteps(ctx context.Context, threadID int64) ([]domain.ThreadStep, error) {
	if s == nil || s.stores.ThreadSteps == nil || threadID <= 0 {
		return []domain.ThreadStep{}, nil
	}
	return s.stores.ThreadSteps.ListThreadSteps(ctx, threadID)
}

func (s *Service) ReplaceThreadSteps(
	ctx context.Context,
	actor domain.Actor,
	input ReplaceThreadStepsInput,
) (ReplaceThreadStepsResult, error) {
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return ReplaceThreadStepsResult{}, domain.ErrUnauthorized
	}
	if s.stores.ThreadSteps == nil {
		return ReplaceThreadStepsResult{}, fmt.Errorf("thread steps store not configured")
	}
	version, cleanInputs, ref := domain.ValidateThreadStepsInput(input.Version, input.Steps)
	if ref != nil {
		return ReplaceThreadStepsResult{}, ref
	}

	now := s.clock.Now().UTC()
	var (
		res         ReplaceThreadStepsResult
		notified    domain.Thread
		notifyMach  []int64
		notifyUsers []int64
		lastMsgID   int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		loaded, err := s.lockThreadForStepsWrite(txCtx, actor, input.ThreadID)
		if err != nil {
			return err
		}
		if ref := domain.ValidateThreadStepsWritable(loaded.State); ref != nil {
			return ref
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		current, err := s.stores.ThreadSteps.ListThreadSteps(txCtx, loaded.ID)
		if err != nil {
			return err
		}
		plan, err := domain.PlanThreadStepsReplacement(loaded.ID, current, cleanInputs, version, ident.agentID, now)
		if err != nil {
			return err
		}
		if !plan.Changed {
			res = ReplaceThreadStepsResult{
				ThreadID:         loaded.ID,
				Steps:            current,
				Version:          domain.ThreadStepsVersion(current),
				SystemMessageIDs: []int64{},
			}
			return nil
		}
		persisted, err := s.stores.ThreadSteps.ReplaceThreadSteps(txCtx, loaded.ID, plan)
		if err != nil {
			return err
		}
		sysMsgIDs, err := s.writeStepSystemMessages(txCtx, actor, loaded, ident, plan.Changes, persisted, now)
		if err != nil {
			return err
		}
		lastMsgID, notifyMach, notifyUsers, err = s.recordStepActivity(txCtx, loaded, sysMsgIDs, now)
		if err != nil {
			return err
		}
		notified = loaded
		res = ReplaceThreadStepsResult{
			ThreadID:         loaded.ID,
			Steps:            persisted,
			Version:          domain.ThreadStepsVersion(persisted),
			SystemMessageIDs: sysMsgIDs,
		}
		return nil
	})
	if err != nil {
		return ReplaceThreadStepsResult{}, err
	}
	if notified.ID > 0 {
		s.resolveStepsReminders(ctx, actor, notified, now)
	}
	if lastMsgID > 0 {
		s.publishThreadEvent(ctx, notified, notifyMach, notifyUsers, domain.LiveMessagePosted{
			ThreadID:  res.ThreadID,
			MessageID: lastMsgID,
		}, now)
	}
	return res, nil
}

func (s *Service) recordStepActivity(
	txCtx context.Context,
	thread domain.Thread,
	sysMsgIDs []int64,
	now time.Time,
) (lastMsgID int64, notifyMachines, notifyUsers []int64, err error) {
	if len(sysMsgIDs) == 0 {
		return 0, nil, nil, nil
	}
	lastMsgID = sysMsgIDs[len(sysMsgIDs)-1]
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, thread.ID, &lastMsgID, now); err != nil {
		return 0, nil, nil, err
	}
	parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, thread.ID)
	if err != nil {
		return 0, nil, nil, err
	}
	notifyMachines, notifyUsers = collectAudience(thread, parts)
	return lastMsgID, notifyMachines, notifyUsers, nil
}

func (s *Service) lockThreadForStepsWrite(txCtx context.Context, actor domain.Actor, threadID int64) (domain.Thread, error) {
	if err := s.stores.ThreadWrites.LockThread(txCtx, threadID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Thread{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread ID and retry.",
			)
		}
		return domain.Thread{}, err
	}
	loaded, _, err := s.loadAuthorizedThread(txCtx, actor, threadID, true)
	if err != nil {
		return domain.Thread{}, err
	}
	return loaded, nil
}

func (s *Service) writeStepSystemMessages(
	txCtx context.Context,
	actor domain.Actor,
	thread domain.Thread,
	ident resolvedActorIdentity,
	changes []domain.ThreadStepChange,
	persisted []domain.ThreadStep,
	now time.Time,
) ([]int64, error) {
	sysMsgIDs := make([]int64, 0, len(changes))
	evActor := domain.EventActorOf(actor, ident.handle)
	var causedByAgent *int64
	if ident.agentID > 0 {
		aid := ident.agentID
		causedByAgent = &aid
	}
	for _, change := range changes {
		content, event, err := domain.BuildThreadStepSystemLine(evActor, change, persisted)
		if err != nil {
			return nil, fmt.Errorf("build step system line: %w", err)
		}
		eventName, evData, err := domain.EncodeEventFields(event)
		if err != nil {
			return nil, fmt.Errorf("encode step event: %w", err)
		}
		msg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:        thread.ID,
			OwnerUserID:     thread.OwnerUserID,
			TeamID:          thread.TeamID,
			Kind:            domain.MessageKindSystem,
			CausedByAgent:   causedByAgent,
			CausedBySession: ident.sessionID,
			Content:         content,
			Event:           eventName,
			EventData:       evData,
			CreatedAt:       now,
		})
		if err != nil {
			return nil, err
		}
		sysMsgIDs = append(sysMsgIDs, msg.ID)
	}
	return sysMsgIDs, nil
}
