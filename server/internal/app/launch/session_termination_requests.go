package launch

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type terminationWake struct {
	machineID int64
	event     domain.LiveActionRequested
}

func (s *Service) wakeForTermination(ctx context.Context, wake terminationWake) {
	s.publishMachineWake(ctx, wake.machineID, wake.event)
}

func (s *Service) RequestSessionTermination(ctx context.Context, actor domain.Actor, targetSessionID int64, rawReason string) (domain.SessionTerminationRequest, bool, error) {
	var none domain.SessionTerminationRequest
	ask, err := s.terminationAskFor(ctx, actor, targetSessionID)
	if err != nil {
		return none, false, err
	}
	if refusal := domain.CheckTerminationAsk(actor, ask); refusal != nil {
		return none, false, refusal
	}
	reason, refusal := domain.NormalizeTerminationRequestReason(rawReason)
	if refusal != nil {
		return none, false, refusal
	}
	req, created, err := s.stores.TerminationRequests.RecordTerminationRequest(ctx, domain.SessionTerminationRequest{
		OwnerUserID:        actor.UserID,
		TargetSessionID:    targetSessionID,
		RequesterSessionID: actor.SessionID,
		Reason:             reason,
		CreatedAt:          s.clock.Now().UTC(),
	})
	if errors.Is(err, domain.ErrNotFound) {
		ask.TargetOpen = false
		return none, false, domain.CheckTerminationAsk(actor, ask)
	}
	return req, created, err
}

func (s *Service) terminationAskFor(ctx context.Context, actor domain.Actor, targetSessionID int64) (domain.TerminationAsk, error) {
	ask := domain.TerminationAsk{TargetSessionID: targetSessionID}
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return ask, nil
	}
	requester, err := s.sessions.GetSessionByID(ctx, actor.SessionID)
	if err != nil {
		return ask, fmt.Errorf("read requester session %d: %w", actor.SessionID, err)
	}
	ask.RequesterOpen = requester.EndedAt == nil
	target, err := s.sessions.GetSessionByID(ctx, targetSessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return ask, domain.NotFound(apiv3.CodeUnknownSession,
			fmt.Sprintf("Session %d was not found.", targetSessionID),
			"Verify the session identifier.")
	}
	if err != nil {
		return ask, err
	}
	ask.TargetMachineID = target.MachineID
	ask.TargetOwnerUserID = target.OwnerUserID
	ask.TargetOpen = target.EndedAt == nil
	if target.OwnerUserID != actor.UserID {
		return ask, nil
	}
	termCtx, err := s.terminationContextFor(ctx, actor, target)
	if err != nil {
		return ask, err
	}
	ask.ActorLineage, ask.TargetLaunchRequesters, err = s.terminationLineageRequesters(ctx, actor, target, termCtx.spawnAct)
	return ask, err
}

func (s *Service) ListSessionTerminationRequests(ctx context.Context, actor domain.Actor) ([]domain.SessionTerminationRequest, error) {
	if refusal := domain.CheckTerminationAnswerer(actor); refusal != nil {
		return nil, refusal
	}
	return s.stores.TerminationRequests.ListPendingTerminationRequests(ctx, actor.UserID)
}

func (s *Service) ApproveSessionTermination(ctx context.Context, actor domain.Actor, requestID int64) (domain.SessionTerminationRequest, domain.Action, error) {
	var action domain.Action
	var wake terminationWake
	req, err := s.answerTerminationRequest(ctx, actor, requestID, domain.SessionTerminationRequestApproved,
		func(txCtx context.Context, req domain.SessionTerminationRequest) error {
			var txErr error
			action, wake, txErr = s.recordTermination(txCtx, actor, req.TargetSessionID, terminationAsk{reason: req.Reason, endReason: apiv3.SessionEndStopRequested})
			return txErr
		})
	if err != nil {
		return domain.SessionTerminationRequest{}, domain.Action{}, err
	}
	s.wakeForTermination(ctx, wake)
	return req, action, nil
}

func (s *Service) RefuseSessionTermination(ctx context.Context, actor domain.Actor, requestID int64) (domain.SessionTerminationRequest, error) {
	return s.answerTerminationRequest(ctx, actor, requestID, domain.SessionTerminationRequestRefused,
		func(txCtx context.Context, req domain.SessionTerminationRequest) error {
			line := domain.TerminationRequestRefusedLine(req.TargetSessionID)
			return s.stores.TerminationRequests.NotifyTerminationRequester(txCtx, req.RequesterSessionID, line, s.clock.Now().UTC())
		})
}

func (s *Service) answerTerminationRequest(
	ctx context.Context,
	actor domain.Actor,
	requestID int64,
	answer domain.SessionTerminationRequestState,
	apply func(context.Context, domain.SessionTerminationRequest) error,
) (domain.SessionTerminationRequest, error) {
	var req domain.SessionTerminationRequest
	if refusal := domain.CheckTerminationAnswerer(actor); refusal != nil {
		return req, refusal
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		locked, txErr := s.stores.TerminationRequests.LockTerminationRequest(txCtx, actor.UserID, requestID)
		if errors.Is(txErr, domain.ErrNotFound) {
			return domain.NotFound(apiv3.CodeNotFound, "Termination request not found.", "Reload the requests.")
		}
		if txErr != nil {
			return txErr
		}
		if refusal := domain.CheckTerminationAnswer(locked.State); refusal != nil {
			return refusal
		}
		now := s.clock.Now().UTC()
		if txErr = s.stores.TerminationRequests.AnswerTerminationRequest(txCtx, locked.ID, answer, actor.UserID, now); txErr != nil {
			return txErr
		}
		locked.State, locked.ClosedAt = answer, &now
		req = locked
		return apply(txCtx, locked)
	})
	if err != nil {
		return domain.SessionTerminationRequest{}, err
	}
	return req, nil
}
