package handoff

import (
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type handoffFeedbackJSON = apiv3.HandoffFeedback

type HandoffJSON = apiv3.Handoff

func HandoffToJSON(h domain.Handoff, ret ...*domain.HandoffReturnStatus) HandoffJSON {
	out := HandoffJSON{
		ID:                 h.ID,
		SessionID:          h.SessionID,
		AgentID:            h.AgentID,
		State:              domain.HandoffState(h.State),
		RequesterKind:      h.RequesterKind,
		RequesterHandle:    h.RequesterHandle,
		Reason:             httpx.NullableStrPtr(h.Reason),
		HandoffNote:        httpx.NullableStrPtr(h.HandoffNote),
		ActionID:           h.ActionID,
		SuccessorSessionID: h.SuccessorSessionID,
		TriggerKind:        domain.HandoffTrigger(h.TriggerKind),
		RequestedAt:        h.RequestedAt.UTC().Format(time.RFC3339Nano),
		DueAt:              httpx.NullableTimeStr(h.DueAt),
		DepositedAt:        httpx.NullableTimeStr(h.DepositedAt),
		DoneAt:             httpx.NullableTimeStr(h.DoneAt),
		AbandonedAt:        httpx.NullableTimeStr(h.AbandonedAt),
		SeenAt:             httpx.NullableTimeStr(h.SeenAt),
	}
	if len(ret) > 0 && ret[0] != nil {
		fb := handoffFeedbackJSON{
			State: domain.HandoffReturnState(ret[0].State),
		}
		if ret[0].ReturnedAt != nil {
			returned := ret[0].ReturnedAt.UTC().Format(time.RFC3339Nano)
			fb.ReturnedAt = &returned
		}
		if ret[0].Deadline != nil {
			deadline := ret[0].Deadline.UTC().Format(time.RFC3339Nano)
			fb.Deadline = &deadline
		}
		out.Feedback = &fb
	}
	return out
}
