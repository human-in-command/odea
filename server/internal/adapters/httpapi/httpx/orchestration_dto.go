package httpx

import (
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// LaunchResultJSON aliases apiv3.LaunchResult so server and connector share
// the exact wire shape.
type LaunchResultJSON = apiv3.LaunchResult

// LevelFallbackJSON aliases apiv3.LevelFallbackDetail so server and connector
// share the exact wire shape.
type LevelFallbackJSON = apiv3.LevelFallbackDetail

func ActionToJSONFor(actor domain.Actor, act domain.Action) apiv3.Action {
	return ActionToJSON(act.WithOriginFor(actor))
}

func ActionToJSON(act domain.Action) apiv3.Action {
	out := apiv3.Action{
		ID:                   act.ID,
		Type:                 act.Type,
		TargetSessionID:      act.TargetSessionID,
		TargetInstallationID: act.TargetInstallationID,
		TargetToolAccountID:  act.TargetToolAccountID,
		RequesterKind:        act.RequesterKind,
		RequesterHandle:      act.RequesterHandle,
		OriginThreadID:       act.OriginThreadID,
		Depth:                act.Depth,
		State:                apiv3.ActionState(act.State),
		Parameters:           RawJSONValue(act.Parameters),
		Result:               RawJSONValue(act.Result),
		RequestedAt:          act.RequestedAt.UTC().Format(time.RFC3339Nano),
		FinishedAt:           NullableTimeStr(act.FinishedAt),
		StructureOrigin:      act.StructureOrigin.Shown(),
	}
	if act.OriginThreadID != nil {
		out.ThreadID = act.OriginThreadID
	}
	return out
}

func LevelFallbackToJSON(fallback *domain.LevelFallback) LevelFallbackJSON {
	return LevelFallbackJSON{
		Requested: fallback.Requested,
		Obtained:  fallback.Obtained,
		Reason:    fallback.Reason,
		Line:      fallback.Line(),
	}
}
