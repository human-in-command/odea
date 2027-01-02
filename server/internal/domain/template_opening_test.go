package domain

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func reviewOpener() SeatedOpener {
	present := func(seat SeatKey) PlanParticipant {
		return PlanParticipant{Party: PlanPartySeat, Seat: seat, Entry: PlanParticipantPresent}
	}
	template := PlanThread{
		Key: "review", Name: "Review", Goal: "Review a change of {name}",
		Participants: []PlanParticipant{
			present("dev"), present("reader"), present("night"),
			{Party: PlanPartySeat, Seat: "lead", Entry: PlanParticipantMayEnter},
			{Party: PlanPartyOwner, Entry: PlanParticipantPresent},
		},
		Wakeups: []PlanWakeup{
			{After: PlanDuration(2 * time.Hour), Seats: []SeatKey{"reader"}, Text: "Is {name} reviewed?"},
			{Every: PlanDuration(24 * time.Hour), Seats: []SeatKey{"reader"}, Text: "Look again"},
		},
		Documents: []PlanDocumentKey{"rules", "style"},
		End:       PlanThreadEnd{Kind: PlanThreadEndsAfterAnswer, Seats: []SeatKey{"reader"}},
	}
	free := template
	free.Key, free.Goal = "free", ""
	return SeatedOpener{
		Crew: Crew{ID: 4, Name: "Shop"}, Seat: "dev", SessionID: 11,
		Version: StructureVersion{
			StructureID: 9, Number: 3, Documents: map[PlanDocumentKey]int64{"rules": 70, "style": 71},
			Plan: StructurePlan{
				Seats: []Seat{
					{Key: "dev", Name: "Developer", Above: "lead", OpensThreads: &SeatThreadOpening{Templates: []SeatThreadTemplate{{Template: "review"}}}},
					{Key: "reader", Name: "Reader", Above: "lead"}, {Key: "night", Name: "Night reader"}, {Key: "lead", Name: "Lead"},
				},
				Templates: []PlanThread{template, free},
			},
		},
		Seated: map[SeatKey][]SeatedSession{
			"dev":    {{SessionID: 10}, {SessionID: 11, OpenRequests: 5}},
			"reader": {{SessionID: 20, OpenRequests: 2}, {SessionID: 21, OpenRequests: 1}, {SessionID: 22, OpenRequests: 1}},
			"lead":   {{SessionID: 30}},
		},
		Documents: map[PlanDocumentKey]int64{"rules": 80},
	}
}

func TestATemplateSaysWhatTheThreadStartsWith(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	opening, err := reviewOpener().OpenFrom("review", "", nil, now)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	wanted := CrewThreadOrigin{
		CrewID: 4, StructureID: 9, Version: 3, Kind: StructureObjectTemplate, Key: "review", OpenedBy: "dev",
		End: PlanThreadEnd{Kind: PlanThreadEndsAfterAnswer, Seats: []SeatKey{"reader"}},
	}
	if !reflect.DeepEqual(opening.Origin, wanted) || opening.Goal != "Review a change of Shop" || !opening.HasOwner {
		t.Errorf("opening = %+v", opening)
	}
	if len(opening.Entering) != 1 || opening.Entering[0].SessionID != 21 {
		t.Errorf("entering = %+v, want the first of the least busy readers", opening.Entering)
	}
	if !reflect.DeepEqual(opening.EmptySeats, []string{"Night reader"}) || !strings.Contains(opening.EmptySeatsHint(), `"Night reader"`) || !strings.Contains(opening.EmptySeatsHint(), "odea join") {
		t.Errorf("empty seats = %v, hint %q", opening.EmptySeats, opening.EmptySeatsHint())
	}
	if len(opening.Pins) != 2 || opening.Pins[0].DocumentID != 80 || opening.Pins[1].DocumentID != 71 {
		t.Errorf("pins = %+v, want the document of the crew before the one of the structure", opening.Pins)
	}
}

func TestTheLeastBusySessionEntersAwakeOrNot(t *testing.T) {
	since := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	for name, tried := range map[string]struct {
		readers []SeatedSession
		enters  int64
	}{
		"only asleep":                              {[]SeatedSession{{SessionID: 20, IsAway: true}}, 20},
		"asleep with nothing to do":                {[]SeatedSession{{SessionID: 21, OpenRequests: 3}, {SessionID: 20, IsAway: true}}, 20},
		"two asleep, the least busy":               {[]SeatedSession{{SessionID: 20, IsAway: true, OpenRequests: 2}, {SessionID: 21, IsAway: true}}, 21},
		"awake younger over hibernated elder":      {[]SeatedSession{{SessionID: 20, IsAway: true, Since: since}, {SessionID: 21, Since: since.Add(time.Hour)}}, 21},
		"non-stopping younger over stopping elder": {[]SeatedSession{{SessionID: 20, IsStopping: true, Since: since}, {SessionID: 21, OpenRequests: 2, Since: since.Add(time.Hour)}}, 21},
	} {
		opener := reviewOpener()
		opener.Seated["reader"] = tried.readers
		opening, err := opener.OpenFrom("review", "", nil, time.Now())
		if err != nil || len(opening.Entering) != 1 || opening.Entering[0].SessionID != tried.enters || len(opening.EmptySeats) != 1 {
			t.Errorf("%s: entering %+v, empty %v, %v, want session %d", name, opening.Entering, opening.EmptySeats, err, tried.enters)
		}
	}
}

func TestANamedSessionEntersInsteadOfTheLeastBusy(t *testing.T) {
	opening, err := reviewOpener().OpenFrom("review", "", []int64{20, 30}, time.Now())
	if err != nil || len(opening.Entering) != 0 {
		t.Errorf("entering = %+v, %v, want nobody besides the named sessions", opening.Entering, err)
	}
}

func TestTheWakeupsOfATemplateCountFromTheOpening(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	opening, err := reviewOpener().OpenFrom("review", "", nil, now)
	if err != nil || len(opening.Wakeups) != 2 {
		t.Fatalf("wake-ups = %+v, %v", opening.Wakeups, err)
	}
	once, daily := opening.Wakeups[0], opening.Wakeups[1]
	if once.Body != "Is Shop reviewed?" || once.IntervalSeconds != nil || !once.FirstFireAt.Equal(now.Add(2*time.Hour)) ||
		once.NextFireAt == nil || !once.NextFireAt.Equal(once.FirstFireAt) || once.EndsAt == nil || !once.EndsAt.Equal(once.FirstFireAt) ||
		once.TargetCrewID == nil || *once.TargetCrewID != 4 || !slices.Equal(once.TargetSeats, []SeatKey{"reader"}) {
		t.Errorf("single wake-up = %+v", once)
	}
	if daily.IntervalSeconds == nil || *daily.IntervalSeconds != 86400 || !daily.FirstFireAt.Equal(now.Add(24*time.Hour)) ||
		daily.EndsAt != nil || daily.TargetCrewID == nil || *daily.TargetCrewID != 4 || !slices.Equal(daily.TargetSeats, []SeatKey{"reader"}) {
		t.Errorf("repeated wake-up = %+v", daily)
	}
}

func TestWhatATemplateRefuses(t *testing.T) {
	for name, tried := range map[string]struct {
		template PlanThreadKey
		goal     string
		says     string
	}{
		"a template that does not exist": {"other", "", `"review"`},
		"another goal":                   {"review", "Something else", "Leave the goal out"},
		"no goal at all":                 {"free", "", "Give a goal"},
	} {
		_, err := reviewOpener().OpenFrom(tried.template, tried.goal, nil, time.Now())
		var refusal *Refusal
		if !errors.As(err, &refusal) || !strings.Contains(refusal.WhatToDo, tried.says) {
			t.Errorf("%s: %v, want what to do with %s", name, err, tried.says)
		}
	}
	for template, goal := range map[PlanThreadKey]string{"free": "Look at the till", "review": "Review a change of Shop"} {
		if opening, err := reviewOpener().OpenFrom(template, goal, nil, time.Now()); err != nil || opening.Goal != goal {
			t.Errorf("%s with the goal %q: %q, %v", template, goal, opening.Goal, err)
		}
	}
	if RefuseTemplateMix(false, false) != nil || RefuseTemplateMix(true, false) == nil || RefuseTemplateMix(false, true) == nil {
		t.Error("a template is refused with a team or without its opener, and only then")
	}
}
