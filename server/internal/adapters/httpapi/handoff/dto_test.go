package handoff

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestHandoffToJSONNullableAndEnumFields(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	h := HandoffToJSON(domain.Handoff{
		ID:              2,
		SessionID:       3,
		AgentID:         4,
		State:           domain.HandoffStateNote,
		RequesterKind:   domain.RequesterKindHuman,
		RequesterHandle: "louis",
		TriggerKind:     domain.HandoffTriggerManual,
		RequestedAt:     ts,
	}, &domain.HandoffReturnStatus{State: domain.HandoffReturnExpected})
	if h.Reason != nil || h.HandoffNote != nil || h.DueAt != nil || h.SeenAt != nil {
		t.Fatalf("expected nil optional fields in handoff: %+v", h)
	}
	if h.Feedback == nil || h.Feedback.State != domain.HandoffReturnExpected {
		t.Fatalf("unexpected feedback: %+v", h.Feedback)
	}
}
