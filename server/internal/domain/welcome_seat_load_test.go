package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWelcomeSeatLoad(t *testing.T) {
	for _, check := range []struct {
		requests int
		load     WelcomeSeatLoad
		want     string
	}{
		{0, WelcomeSeatLoad{}, "Your load: no open request."},
		{1, WelcomeSeatLoad{}, "Your load: 1 open request."},
		{0, WelcomeSeatLoad{Received: 1, Others: 1}, "Your load: no open request · since this place was taken, 1 message received in the threads you are still in and none sent, with 1 other."},
		{2, WelcomeSeatLoad{Sent: 3}, "Your load: 2 open requests · since this place was taken, no message received in the threads you are still in and 3 sent."},
	} {
		if got := welcomeSeatLoad(check.requests, check.load); got != check.want {
			t.Errorf("the load = %q, want %q", got, check.want)
		}
	}
}

func TestWelcomeSheetTellsWhoMayAskForAThread(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	const warning = "Your seat is open to the outside"
	for name, check := range map[string]struct {
		total      PlanCount
		requesters []SeatThreadRequester
		want       string
		warned     bool
	}{
		"the owner only":   {PlanCount{AtMost: 4}, nil, `, 2 at most) · may not question Alice`, false},
		"the other agents": {PlanCount{AtMost: 4}, []SeatThreadRequester{SeatThreadForOwnerAgents}, `, 2 at most), at the request of the other agents of Alice ·`, false},
		"the outside":      {PlanCount{Unlimited: true}, []SeatThreadRequester{SeatThreadForOutside}, `, 2 at most), at the request of the outside ·`, true},
		"no thread at all": {PlanCount{}, AllSeatThreadRequesters(), `opens no thread · may not question Alice`, false},
	} {
		data := seatedWelcomeData(now, "desk", nil)
		opening := data.Seat.Plan.Seats[2].OpensThreads
		opening.Total, opening.OnRequestOf = &check.total, check.requesters
		sheet := RenderWelcomeSheet(data, now)
		if !strings.Contains(sheet, check.want) || strings.Contains(sheet, warning) != check.warned {
			t.Errorf("%s: want %q, warned %t:\n%s", name, check.want, check.warned, sheet)
		}
	}
}

func TestWelcomeSheetGivesTheKeyOfEachTemplate(t *testing.T) {
	limit := 3
	held := &WelcomeSeat{Crew: "Shop", Plan: StructurePlan{Templates: []PlanThread{{Key: "incident", Name: "Ongoing incident"}, {Key: "case", Name: "Case of {name}"}}}}
	got := welcomeSeatTemplates([]SeatThreadTemplate{{Template: "incident", AtMost: &limit}, {Template: "case"}}, held, "Alice")
	if want := []string{`"Ongoing incident" (--template incident, 3 at most)`, `"Case of Shop" (--template case)`}; !slices.Equal(got, want) {
		t.Errorf("templates = %q, want %q", got, want)
	}
}
