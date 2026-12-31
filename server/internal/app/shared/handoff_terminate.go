package shared

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type HandoffTerminateInput struct {
	Session            TerminatePayloadInput
	HandoffID          int64
	Successor          string
	Spawn              *domain.Action
	OriginThreadID     *int64
	InstallationID     *int64
	RequesterKind      domain.RequesterKind
	RequesterAgentID   *int64
	RequesterSessionID *int64
	RequesterHandle    string
}

func HandoffTerminateAction(in HandoffTerminateInput, now time.Time) (domain.Action, error) {
	payload := in.Session
	payload.Reason = domain.HandoffEndReason(in.Successor)
	payload.EndReason = apiv3.SessionEndHandoff
	payload.HandoffID = in.HandoffID
	payload.SpawnAct = in.Spawn
	params, err := MarshalTerminateActionParams(payload)
	if err != nil {
		return domain.Action{}, err
	}
	sid := payload.SessionID
	act := domain.Action{
		Type:                 domain.ActionTypeSessionTerminate,
		TargetSessionID:      &sid,
		TargetInstallationID: in.InstallationID,
		RequesterKind:        in.RequesterKind,
		RequesterAgentID:     in.RequesterAgentID,
		RequesterSessionID:   in.RequesterSessionID,
		RequesterHandle:      in.RequesterHandle,
		OriginThreadID:       in.OriginThreadID,
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           params,
		RequestedAt:          now,
	}
	if in.Spawn != nil {
		parent := in.Spawn.ID
		act.ParentActionID = &parent
	}
	return act, nil
}

func SessionWaitsForGentleEnd(ctx context.Context, store ports.PresenceStore, sessionID int64) (bool, error) {
	if store == nil {
		return false, nil
	}
	pres, err := store.GetPresence(ctx, sessionID)
	if err != nil {
		return true, err
	}
	return pres != nil && pres.InTurn != nil && *pres.InTurn, nil
}
