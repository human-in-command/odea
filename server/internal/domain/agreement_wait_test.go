package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func pendingWait(approver SeatKey, asked time.Time) AgreementWait {
	return AgreementWait{
		SeatWait: SeatWait{AskedAt: asked},
		Agreement: CrewAgreement{State: CrewAgreementPending, NeededAgreement: NeededAgreement{
			Asker: waitRequester(10, "billing"), Approver: CrewMember{Party: PlanPartySeat, Seat: approver},
		}},
		Told: []int64{20},
	}
}

func TestAnAgreementIsRemindedThenMovesUp(t *testing.T) {
	t.Parallel()
	owner := CrewMember{Party: PlanPartyOwner}
	office, lead := CrewMember{Party: PlanPartySeat, Seat: "office"}, CrewMember{Party: PlanPartySeat, Seat: "lead"}
	asleep := waitSession(20, "office")
	asleep.CanAnswer = false
	full := []CrewSession{waitSession(10, "billing"), waitSession(20, "office"), waitSession(30, "lead")}
	reminded := pendingWait("office", seatWaitStart)
	reminded.RemindedAt = seatWaitStart.Add(2 * time.Hour)
	paused := reminded
	paused.IsOnHold = true
	answered := reminded
	answered.Agreement.State = CrewAgreementAccepted
	atOwner := reminded
	atOwner.Agreement.Approver = owner
	lowered := pendingWait("billing", seatWaitStart)
	lowered.RemindedAt, lowered.Agreement.Asker = seatWaitStart.Add(2*time.Hour), waitRequester(20, "office")
	for _, tc := range []struct {
		name     string
		wait     AgreementWait
		sessions []CrewSession
		after    time.Duration
		step     SeatWaitStep
		approver CrewMember
		tell     []int64
	}{
		{"before the delay", pendingWait("office", seatWaitStart), full, time.Hour, SeatWaitNothing, office, nil},
		{"a reminder", pendingWait("office", seatWaitStart), full, 2 * time.Hour, SeatWaitRemind, office, []int64{20}},
		{"the seat above", reminded, full, 4 * time.Hour, SeatWaitMoveUp, lead, []int64{30}},
		{"the owner when nobody is above", reminded, full[:2], 4 * time.Hour, SeatWaitMoveUp, owner, nil},
		{"at once when nobody of the seat is awake", pendingWait("office", seatWaitStart), []CrewSession{asleep, full[2]}, time.Minute, SeatWaitMoveUp, lead, []int64{30}},
		{"the colleague of a session that ended", pendingWait("office", seatWaitStart), []CrewSession{waitSession(21, "office"), full[2]}, time.Minute, SeatWaitNothing, office, []int64{21}},
		{"above the seat that asked", lowered, full, 4 * time.Hour, SeatWaitMoveUp, lead, []int64{30}},
		{"a paused crew", paused, full, 9 * time.Hour, SeatWaitNothing, office, nil},
		{"already answered", answered, full, 9 * time.Hour, SeatWaitNothing, office, nil},
		{"already at the owner", atOwner, full, 9 * time.Hour, SeatWaitNothing, owner, nil},
	} {
		got := CrewWork{Situation: waitSituation(tc.sessions...)}.FollowAgreement(tc.wait, seatWaitStart.Add(tc.after))
		if got.Step != tc.step || got.Approver != tc.approver || !slices.Equal(got.Tell, tc.tell) {
			t.Errorf("%s: %+v, want %s to %+v, telling %v", tc.name, got, tc.step, tc.approver, tc.tell)
		}
	}
}

func TestAnAgreementMovedUpNamesTheSeatItLeaves(t *testing.T) {
	t.Parallel()
	above := waitSession(30, "lead")
	for seat, want := range map[SeatKey]string{
		"office": `no session of the seat "` + waitSeatName(t, "office") + `" is awake to answer`,
		"gone":   "the seat that held it is no longer in the structure",
	} {
		moved := CrewWork{Situation: waitSituation(above)}.FollowAgreement(pendingWait(seat, seatWaitStart), seatWaitStart.Add(time.Minute))
		for _, line := range []string{moved.LineToApprover("Agreement 1."), moved.LineToAsker()} {
			if moved.Step != SeatWaitMoveUp || !strings.Contains(line, want) {
				t.Errorf("seat %q: %s %q, want %q", seat, moved.Step, line, want)
			}
		}
	}
}

func waitSeatName(t *testing.T, key SeatKey) string {
	t.Helper()
	seat, isPlanned := waitSituation().Plan.SeatOf(key)
	if !isPlanned {
		t.Fatalf("seat %q is not in the plan", key)
	}
	return seat.Name
}
