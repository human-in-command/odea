package domain

import (
	"testing"
	"time"
)

func TestAttentionWaitingHandoffOverOneHour(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	facts := AttentionFacts{
		Crew: Crew{ID: 3, Name: "Support"},
		Plan: StructurePlan{Seats: []Seat{{Key: "lead", Name: "Lead"}, {Key: "dev", Name: "Dev", Above: "lead"}}},
		Holds: []SeatHold{
			{Seat: "lead"},
			{Seat: "dev"},
		},
		Handoffs: []AttentionHandoff{
			{HandoffID: 1, Seat: "dev", Since: now.Add(-time.Hour), ThreadID: 10, Cause: HandoffWaitNoModel},
			{HandoffID: 2, Seat: "dev", Since: now.Add(-61 * time.Minute), ThreadID: 11, Cause: HandoffWaitNoModel},
			{HandoffID: 3, Seat: "lead", Since: now.Add(-2 * time.Hour), ThreadID: 12, Cause: HandoffWaitLevelsUnread},
		},
	}

	got := facts.Attention(now)
	if len(got) != 2 {
		t.Fatalf("Attention = %+v, want 2 waiting handoffs over 1h", got)
	}
	if got[0].Kind != AttentionHandoffWaiting || got[0].Seat != "lead" || got[0].WaitCause != HandoffWaitLevelsUnread || got[0].NextStep != AttentionOpenThread || got[0].ThreadID != 12 {
		t.Errorf("got[0] = %+v, want unread-levels handoff on lead opening thread 12", got[0])
	}
	if got[1].Kind != AttentionHandoffWaiting || got[1].Seat != "dev" || got[1].WaitCause != HandoffWaitNoModel || got[1].NextStep != AttentionChangeStructure {
		t.Errorf("got[1] = %+v, want no_model handoff on dev changing structure", got[1])
	}
}
