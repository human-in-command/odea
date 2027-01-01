package domain

import (
	"slices"
	"testing"

	"odea/shared/apiv3"
)

func TestSeatHoldEndOfSession(t *testing.T) {
	want := map[SessionEndReason]SeatHoldEnd{
		apiv3.SessionEndStopRequested: SeatHoldStopped,
		apiv3.SessionEndHandoff:       SeatHoldStopped,
		apiv3.SessionEndHibernated:    SeatHoldStopped,
		apiv3.SessionEndFailed:        SeatHoldStopped,
		apiv3.SessionEndRestarted:     SeatHoldStopped,
		apiv3.SessionEndSessionLeft:   SeatHoldEndedByItself,
		apiv3.SessionEndDetached:      SeatHoldEndedByItself,
		apiv3.SessionEndExpired:       SeatHoldExpired,
		apiv3.SessionEndTokenRevoked:  SeatHoldMachineRevoked,
	}
	for _, reason := range apiv3.AllSessionEndReasons() {
		if got := SeatHoldEndOfSession(reason, false); got != want[reason] {
			t.Errorf("a session ended by %q ends its place with %q, want %q", reason, got, want[reason])
		}
		if got := SeatHoldEndOfSession(reason, true); got != SeatHoldHandoffAbandoned {
			t.Errorf("an abandoned handoff after %q ends the place with %q", reason, got)
		}
	}
	for _, kept := range []SeatHoldEnd{SeatHoldFreedByOwner, SeatHoldMerged, SeatHoldLaunchFailed} {
		if slices.Contains(SeatHoldEndsGivingBack(), kept) {
			t.Errorf("a place ended by %q is given back to a resumed session", kept)
		}
	}
}

func TestPlanCountHasRoom(t *testing.T) {
	for _, tc := range []struct {
		count PlanCount
		taken int
		want  bool
	}{
		{PlanCount{AtMost: 0}, 0, false},
		{PlanCount{AtMost: 2}, 1, true},
		{PlanCount{AtMost: 2}, 2, false},
		{PlanCount{AtMost: 2}, 3, false},
		{PlanCount{Unlimited: true}, 40, true},
	} {
		if got := tc.count.HasRoom(tc.taken); got != tc.want {
			t.Errorf("%+v with %d taken: room = %v, want %v", tc.count, tc.taken, got, tc.want)
		}
	}
}
