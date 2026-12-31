package launch

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func isReliefLaunch(params []byte) bool {
	decoded, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](params)
	return values != nil && decoded.CreditSwitch
}

func (s *Service) endedReliefSuccessor(ctx context.Context, machineID int64, key string) (domain.SessionDetail, bool, error) {
	sessionID, err := s.stores.Relief.FindReliefSuccessorByKey(ctx, machineID, key)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.SessionDetail{}, false, nil
	}
	if err != nil {
		return domain.SessionDetail{}, false, err
	}
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if err != nil {
		return domain.SessionDetail{}, false, err
	}
	return sess, true, nil
}

func (s *Service) spawnReliefRetry(
	txCtx context.Context,
	actor domain.Actor,
	refused domain.SessionDetail,
	failedAct domain.Action,
	kind apiv3.TurnFailureKind,
	cause string,
	now time.Time,
) (*domain.Action, error) {
	params, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](failedAct.Parameters)
	if values == nil {
		return nil, nil
	}
	var err error
	note := ""
	if params.Instruction != nil {
		note = *params.Instruction
	}
	failedAct.Parameters, err = s.withLeftAccountTried(txCtx, params)
	if err != nil {
		return nil, err
	}
	var handoffID int64
	retry, err := s.spawnChainRetry(txCtx, actor, failedAct, kind, cause, now, func(next *apiv3.SpawnParameters) error {
		next.PredecessorID, next.PredecessorSessionID = &refused.ID, &refused.ID
		if provider := providerOfAction(failedAct); provider != "" {
			next.FromProvider = &provider
		}
		next.HandoffID = nil
		stored, err := json.Marshal(next)
		if err != nil {
			return err
		}
		owner, dueAt := actor.UserID, now.Add(15*time.Minute)
		created, err := s.stores.Relief.CreateHandoff(txCtx, domain.Handoff{
			SessionID: refused.ID, AgentID: refused.AgentID, State: domain.HandoffStateNote,
			RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea", OwnerUserID: &owner,
			Parameters: stored, HandoffNote: note, Reason: "Replacement refused on its first turn: " + cause,
			RequestedAt: now, DueAt: &dueAt, DepositedAt: &now, TriggerKind: "auto",
		})
		if err != nil {
			return err
		}
		handoffID = created.ID
		next.HandoffID = &handoffID
		return nil
	})
	if err != nil || retry == nil {
		return nil, err
	}
	if _, err := s.stores.Relief.UpdateHandoffNoteAndLaunch(txCtx, handoffID, note, retry.ID, now); err != nil {
		return nil, err
	}
	return retry, nil
}

func (s *Service) relaunchRejectedRelief(txCtx context.Context, actor domain.Actor, rejected domain.Action, cause string, now time.Time) (*domain.Action, error) {
	handoff, err := s.stores.Relief.GetHandoffByActionID(txCtx, rejected.ID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && handoff.State != domain.HandoffStateLaunch) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	params, values := apiv3.DecodeActionParameters[apiv3.SpawnParameters](rejected.Parameters)
	if values == nil {
		return nil, nil
	}
	rejected.Parameters, err = s.withLeftAccountTried(txCtx, params)
	if err != nil {
		return nil, err
	}
	retry, err := s.spawnChainRetry(txCtx, actor, rejected, apiv3.TurnFailureCredential, cause, now, nil)
	if err != nil || retry == nil {
		return nil, err
	}
	return retry, s.stores.Relief.RepointHandoffLaunch(txCtx, handoff.ID, retry.ID, now)
}

func (s *Service) withLeftAccountTried(txCtx context.Context, params apiv3.SpawnParameters) ([]byte, error) {
	if params.PredecessorID != nil {
		left, err := s.sessions.GetSessionByID(txCtx, *params.PredecessorID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		if err == nil && left.ToolAccountID != nil {
			params.Tried = domain.AppendTried(params.Tried, *left.ToolAccountID, "", false)
		}
	}
	return json.Marshal(params)
}
