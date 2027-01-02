package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func presentSeat(key SeatKey) PlanParticipant {
	return PlanParticipant{Party: PlanPartySeat, Seat: key, Entry: PlanParticipantPresent}
}

func planSeat(key, above SeatKey, held int) Seat {
	return Seat{
		Key: key, Name: "Seat " + string(key), Above: above,
		Levels: SeatLevels{Highest: CognitiveLevelExpert}, HeldBy: PlanCount{AtMost: held},
		AnswerWithin: SeatAnswerWithinDefault, SessionsEnd: SeatSessionEndsWhenStopped,
	}
}

func standingThread(key PlanThreadKey, participants ...PlanParticipant) PlanThread {
	return PlanThread{
		Key: key, Name: "Thread " + string(key), Goal: "Work of {name}.",
		Participants: participants, End: PlanThreadEnd{Kind: PlanThreadEndsNever},
	}
}

func supportStructure() Structure {
	threshold, under := 3, 4
	owner := PlanParticipant{Party: PlanPartyOwner, Entry: PlanParticipantPresent, WokenByAll: true}
	desk, billing := planSeat("desk", "", 1), planSeat("billing", "desk", 2)
	desk.Brief, desk.SessionsUnder, desk.QuestionsOwner = "Sort the requests of {name}.", &under, true
	billing.ReinforceAt = &threshold
	billing.Levels.Lowest = CognitiveLevelStandard
	billing.OpensThreads = &SeatThreadOpening{
		Total:       &PlanCount{Unlimited: true},
		Templates:   []SeatThreadTemplate{{Template: "invoice", AtMost: &threshold}},
		OnRequestOf: []SeatThreadRequester{SeatThreadForOutside},
	}
	daily := standingThread("daily", presentSeat("desk"), presentSeat("billing"))
	daily.Documents = []PlanDocumentKey{"price-list"}
	daily.Wakeups = []PlanWakeup{
		{Days: []PlanWeekday{PlanMonday, PlanFriday}, At: "09:00", Seats: []SeatKey{"billing"}, Text: "Check <late> invoices."},
		{Every: PlanDuration(90 * 60 * 1e9), Seats: []SeatKey{"desk"}, Text: "Anything waiting?"},
	}
	invoice := PlanThread{
		Key: "invoice", Name: "One invoice",
		Participants: []PlanParticipant{
			presentSeat("billing"),
			{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantMayEnter},
			{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter},
		},
		Wakeups: []PlanWakeup{{After: PlanDuration(26 * 3600 * 1e9), Seats: []SeatKey{"billing"}, Text: "Still open?"}},
		End:     PlanThreadEnd{Kind: PlanThreadEndsAfterAnswer, Seats: []SeatKey{"desk"}},
	}
	return Structure{
		Name: "Support", Purpose: "Answer the customers of a shop.",
		Plan: StructurePlan{
			Seats:     []Seat{desk, billing},
			Threads:   []PlanThread{standingThread("owner", owner, presentSeat("desk")), daily},
			Templates: []PlanThread{invoice},
		},
	}
}

func TestValidateStructureAcceptsAPlan(t *testing.T) {
	if refusal := ValidateStructure(supportStructure()); refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
}

type brokenPlan struct {
	name  string
	spoil func(*Structure)
	field string
	why   string
	code  PlanProblemCode
}

func checkBrokenPlans(t *testing.T, cases []brokenPlan) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			structure := supportStructure()
			tc.spoil(&structure)
			refusal := ValidateStructure(structure)
			if refusal == nil || refusal.Code != apiv3.CodeInvalidField || refusal.WhatToDo == "" {
				t.Fatalf("got %v, want a refusal with a way out", refusal)
			}
			if !strings.Contains(refusal.Why, tc.why) {
				t.Errorf("why = %q, want it to contain %q", refusal.Why, tc.why)
			}
			if len(refusal.Fields) != 1 || refusal.Fields[0].Name != tc.field {
				t.Errorf("fields = %v, want %q", refusal.Fields, tc.field)
			}
			if problem, known := refusal.PlanProblem(); !known || problem.Code != tc.code {
				t.Errorf("problem = %+v, want the code %q", problem, tc.code)
			}
		})
	}
}

func seatAt(structure *Structure, index int) *Seat { return &structure.Plan.Seats[index] }

func openedByBothSeats(awaited ...SeatKey) Structure {
	structure := supportStructure()
	structure.Plan.Templates[0].End.Seats = awaited
	seatAt(&structure, 0).OpensThreads = &SeatThreadOpening{
		Total: &PlanCount{AtMost: 1}, Templates: []SeatThreadTemplate{{Template: "invoice"}},
	}
	return structure
}

func TestValidateStructureAcceptsOpenersThatCanAskEachOther(t *testing.T) {
	if refusal := ValidateStructure(openedByBothSeats("desk", "billing")); refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
}

func TestValidateStructureAcceptsNeverAndTheAnswerOfTheOwner(t *testing.T) {
	never := 0
	structure := supportStructure()
	seatAt(&structure, 0).SessionsUnder = &never
	seatAt(&structure, 0).OpensThreads = &SeatThreadOpening{Total: &PlanCount{}}
	invoice := &structure.Plan.Templates[0]
	invoice.Participants = append(invoice.Participants, PlanParticipant{Party: PlanPartyOwner, Entry: PlanParticipantMayEnter})
	invoice.End = PlanThreadEnd{Kind: PlanThreadEndsAfterAnswer, Owner: true}
	if refusal := ValidateStructure(structure); refusal != nil {
		t.Fatalf("refused: %s", refusal.Why)
	}
}

func TestValidateStructureRefusesABrokenSeat(t *testing.T) {
	zero, one, below := 0, 1, -1
	checkBrokenPlans(t, []brokenPlan{
		{"no name", func(s *Structure) { s.Name = " " }, "name", "name of the structure", PlanProblemStructureName},
		{"purpose on two lines", func(s *Structure) { s.Purpose = "a\nb" }, "purpose", "is for", PlanProblemStructurePurpose},
		{"no seat", func(s *Structure) { s.Plan = StructurePlan{} }, "place", "No seat is placed under the owner", PlanProblemNoTopSeat},
		{"two top seats", func(s *Structure) { seatAt(s, 1).Above = "" }, "place", "both placed under the owner", PlanProblemTwoTopSeats},
		{"unknown seat above", func(s *Structure) { seatAt(s, 1).Above = "legal" }, "place", "not a seat of this plan", PlanProblemSeatAboveUnknown},
		{"loop", func(s *Structure) {
			s.Plan.Seats = append(s.Plan.Seats, planSeat("legal", "audit", 1), planSeat("audit", "legal", 1))
		}, "place", "loop", PlanProblemSeatLoop},
		{"duplicate key", func(s *Structure) { s.Plan.Seats = append(s.Plan.Seats, *seatAt(s, 1)) }, "place", "Two seats", PlanProblemSeatKeyTaken},
		{"bad key", func(s *Structure) { s.Plan.Seats = []Seat{planSeat("Desk", "", 1)} }, "place", "not valid", PlanProblemSeatKey},
		{"long brief", func(s *Structure) { seatAt(s, 0).Brief = strings.Repeat("é", 1501) }, "brief", "too long", PlanProblemSeatBriefTooLong},
		{"no highest level", func(s *Structure) { seatAt(s, 0).Levels.Highest = "" }, "levels", "levels", PlanProblemSeatLevels},
		{"unknown lowest level", func(s *Structure) { seatAt(s, 0).Levels.Lowest = "huge" }, "levels", "levels", PlanProblemSeatLevels},
		{"lowest above highest", func(s *Structure) { seatAt(s, 1).Levels.Lowest = CognitiveLevelMax }, "levels", "levels", PlanProblemSeatLevels},
		{"held by nobody", func(s *Structure) { seatAt(s, 0).HeldBy = PlanCount{} }, "held_by", "how many", PlanProblemSeatHeldBy},
		{"unlimited with a number", func(s *Structure) { seatAt(s, 0).HeldBy = PlanCount{AtMost: 2, Unlimited: true} }, "held_by", "how many", PlanProblemSeatHeldBy},
		{"threshold of zero", func(s *Structure) { seatAt(s, 1).ReinforceAt = &zero }, "reinforce_at", "threshold", PlanProblemSeatReinforceAt},
		{"threshold on a single holder", func(s *Structure) { seatAt(s, 0).ReinforceAt = &one }, "reinforce_at", "threshold", PlanProblemSeatReinforceAt},
		{"total under below zero", func(s *Structure) { seatAt(s, 0).SessionsUnder = &below }, "sessions_under", "below 0", PlanProblemSeatSessionsUnder},
		{"no delay", func(s *Structure) { seatAt(s, 0).AnswerWithin = 0 }, "answer_within", "delay", PlanProblemSeatAnswerWithin},
		{"no end of sessions", func(s *Structure) { seatAt(s, 0).SessionsEnd = "" }, "sessions_end", "sessions end", PlanProblemSeatSessionsEnd},
		{"no total of threads", func(s *Structure) { seatAt(s, 1).OpensThreads.Total = nil }, "opens_threads", "total", PlanProblemOpeningTotal},
		{"total of threads below zero", func(s *Structure) {
			seatAt(s, 1).OpensThreads.Total.AtMost = -1
			seatAt(s, 1).OpensThreads.Total.Unlimited = false
		}, "opens_threads", "total", PlanProblemOpeningTotal},
		{"unknown template", func(s *Structure) { s.Plan.Templates = nil }, "opens_threads", "does not have", PlanProblemOpeningTemplateUnknown},
		{"no number for a template", func(s *Structure) {
			seatAt(s, 1).OpensThreads.Templates[0].AtMost = &zero
		}, "opens_threads", "no valid number", PlanProblemOpeningTemplateNumber},
		{"template listed twice", func(s *Structure) {
			opening := seatAt(s, 1).OpensThreads
			opening.Templates = append(opening.Templates, opening.Templates[0])
		}, "opens_threads", "twice", PlanProblemOpeningTemplateRepeated},
		{"requester that no template counts", func(s *Structure) {
			seatAt(s, 1).OpensThreads.OnRequestOf = []SeatThreadRequester{SeatThreadForOwnerAgents}
		}, "opens_threads", "When another agent of the owner asks seat \"billing\" for a thread, Odea must know which template to open. None", PlanProblemRequesterWithoutTemplate},
		{"requester that two templates count", func(structure *Structure) {
			second := structure.Plan.Templates[0]
			second.Key = "refund"
			structure.Plan.Templates = append(structure.Plan.Templates, second)
			opening := seatAt(structure, 1).OpensThreads
			opening.Templates = append(opening.Templates, SeatThreadTemplate{Template: "refund"})
		}, "opens_threads", "When someone from outside asks seat \"billing\" for a thread, Odea must know which template to open. Several have them among their participants: \"invoice\", \"refund\".", PlanProblemRequesterSeveralTemplates},
		{"requester twice", func(s *Structure) {
			seatAt(s, 1).OpensThreads.OnRequestOf = []SeatThreadRequester{SeatThreadForOutside, SeatThreadForOutside}
		}, "opens_threads", "may ask", PlanProblemRequesterList},
		{"seat sharing no thread with the seat above", func(s *Structure) {
			s.Plan.Threads = s.Plan.Threads[:1]
		}, "place", "shares no standing thread with seat", PlanProblemSeatApartFromSeatAbove},
		{"top seat sharing no thread with the owner", func(s *Structure) {
			s.Plan.Threads = s.Plan.Threads[1:]
		}, "place", "shares no standing thread with the owner", PlanProblemSeatApartFromOwner},
		{"seat only allowed to enter", func(s *Structure) {
			s.Plan.Threads[1].Participants[1].Entry = PlanParticipantMayEnter
			s.Plan.Threads[1].Wakeups = nil
		}, "place", "shares no standing thread", PlanProblemSeatApartFromSeatAbove},
	})
}

func TestValidateStructureRefusesABrokenThread(t *testing.T) {
	daily := func(s *Structure) *PlanThread { return &s.Plan.Threads[1] }
	invoice := func(s *Structure) *PlanThread { return &s.Plan.Templates[0] }
	wakeup := func(s *Structure) *PlanWakeup { return &s.Plan.Threads[1].Wakeups[0] }
	checkBrokenPlans(t, []brokenPlan{
		{"bad key", func(s *Structure) { daily(s).Key = "Daily" }, "key", "not valid", PlanProblemThreadKey},
		{"key of a template taken", func(s *Structure) { invoice(s).Key = "daily"; seatAt(s, 1).OpensThreads = nil }, "key", "Two threads", PlanProblemThreadKeyTaken},
		{"no name", func(s *Structure) { daily(s).Name = "" }, "name", "name of thread", PlanProblemThreadName},
		{"standing thread without goal", func(s *Structure) { daily(s).Goal = " " }, "goal", "goal", PlanProblemThreadGoal},
		{"long goal", func(s *Structure) { invoice(s).Goal = strings.Repeat("é", 601) }, "goal", "goal", PlanProblemThreadGoal},
		{"unknown party", func(s *Structure) { daily(s).Participants[0].Party = "bot" }, "participants", "unknown kind", PlanProblemParticipantKind},
		{"no entry", func(s *Structure) { daily(s).Participants[0].Entry = "" }, "participants", "unknown kind", PlanProblemParticipantKind},
		{"unknown seat", func(s *Structure) { invoice(s).Participants[0].Seat = "legal" }, "participants", "does not have", PlanProblemParticipantSeatUnknown},
		{"owner with a seat", func(s *Structure) { s.Plan.Threads[0].Participants[0].Seat = "desk" }, "participants", "not a seat", PlanProblemParticipantSeatNeedless},
		{"participant twice", func(s *Structure) {
			daily(s).Participants = append(daily(s).Participants, presentSeat("desk"))
		}, "participants", "twice", PlanProblemParticipantRepeated},
		{"outside in the thread of the owner", func(s *Structure) {
			thread := &s.Plan.Threads[0]
			thread.Participants = append(thread.Participants, PlanParticipant{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter})
		}, "participants", "lets the outside in", PlanProblemOwnerThreadOutside},
		{"no moment", func(s *Structure) { wakeup(s).Days, wakeup(s).At = nil, "" }, "wakeups", "one way", PlanProblemWakeupMoment},
		{"two moments", func(s *Structure) { wakeup(s).Every = SeatAnswerWithinDefault }, "wakeups", "one way", PlanProblemWakeupMoment},
		{"delay below a minute", func(s *Structure) { invoice(s).Wakeups[0].After = 1 }, "wakeups", "delay", PlanProblemWakeupDelay},
		{"days without time", func(s *Structure) { wakeup(s).At = "" }, "wakeups", "days or a time", PlanProblemWakeupDays},
		{"time without days", func(s *Structure) { wakeup(s).Days = nil }, "wakeups", "days or a time", PlanProblemWakeupDays},
		{"short time", func(s *Structure) { wakeup(s).At = "9:00" }, "wakeups", "days or a time", PlanProblemWakeupDays},
		{"day twice", func(s *Structure) { wakeup(s).Days = []PlanWeekday{PlanMonday, PlanMonday} }, "wakeups", "days or a time", PlanProblemWakeupDays},
		{"wakes nobody", func(s *Structure) { wakeup(s).Seats = nil }, "wakeups", "wakes no seat", PlanProblemWakeupNoSeat},
		{"wakes a seat that may only enter", func(s *Structure) { invoice(s).Wakeups[0].Seats = []SeatKey{"desk"} }, "wakeups", "wrongly", PlanProblemWakeupSeatAbsent},
		{"after in a standing thread", func(s *Structure) {
			wakeup(s).Days, wakeup(s).At, wakeup(s).After = nil, "", SeatAnswerWithinDefault
		}, "wakeups", "from an opening", PlanProblemWakeupAfterInStanding},
		{"days in a template", func(s *Structure) {
			invoice(s).Wakeups[0] = PlanWakeup{Days: []PlanWeekday{PlanMonday}, At: "09:00", Seats: []SeatKey{"billing"}, Text: "Still open?"}
		}, "wakeups", "days of the week", PlanProblemWakeupDaysInTemplate},
		{"an opener with no one else to ask", func(s *Structure) {
			*s = openedByBothSeats("billing")
		}, "end", `Seat "billing" may open`, PlanProblemEndOnlyOpener},
		{"answer awaited from the only seat that opens it", func(s *Structure) {
			invoice(s).End.Seats = []SeatKey{"billing"}
		}, "end", "no one else", PlanProblemEndOnlyOpener},
		{"too many participants", func(s *Structure) {
			daily(s).Participants = make([]PlanParticipant, PlanParticipantsMax+1)
		}, "participants", "more than", PlanProblemTooMany},
		{"too many wake-ups", func(s *Structure) { daily(s).Wakeups = make([]PlanWakeup, PlanWakeupsMax+1) }, "wakeups", "more than", PlanProblemTooMany},
		{"too many documents", func(s *Structure) {
			daily(s).Documents = make([]PlanDocumentKey, PlanDocumentsMax+1)
		}, "documents", "more than", PlanProblemTooMany},
		{"endless key of a seat", func(s *Structure) { seatAt(s, 1).Key = SeatKey(strings.Repeat("a", 41)) }, "place", "41 characters", PlanProblemSeatKey},
		{"endless key of a thread", func(s *Structure) { daily(s).Key = PlanThreadKey(strings.Repeat("a", 41)) }, "key", "41 characters", PlanProblemThreadKey},
		{"too many seats ending a thread", func(s *Structure) { invoice(s).End.Seats = make([]SeatKey, StructureSeatsMax+1) }, "end", "51 seats whose answer", PlanProblemTooMany},
		{"too many seats woken", func(s *Structure) { wakeup(s).Seats = make([]SeatKey, StructureSeatsMax+1) }, "wakeups", "51 seats in a wake-up", PlanProblemTooMany},
		{"too many days", func(s *Structure) { wakeup(s).Days = make([]PlanWeekday, 8) }, "wakeups", "8 days in a wake-up", PlanProblemTooMany},
		{"too many templates to open from", func(s *Structure) {
			seatAt(s, 1).OpensThreads.Templates = make([]SeatThreadTemplate, StructureThreadsMax+1)
		}, "opens_threads", "101 templates", PlanProblemTooMany},
		{"too many parties to open for", func(s *Structure) {
			seatAt(s, 1).OpensThreads.OnRequestOf = make([]SeatThreadRequester, 3)
		}, "opens_threads", "3 parties", PlanProblemTooMany},
		{"too many threads", func(s *Structure) { s.Plan.Threads = make([]PlanThread, StructureThreadsMax) }, "threads", "more than", PlanProblemTooMany},
		{"too many seats", func(s *Structure) { s.Plan.Seats = make([]Seat, StructureSeatsMax+1) }, "seats", "more than", PlanProblemTooMany},
		{"empty text", func(s *Structure) { wakeup(s).Text = "" }, "wakeups", "text", PlanProblemWakeupText},
		{"document twice", func(s *Structure) { daily(s).Documents = []PlanDocumentKey{"a", "a"} }, "documents", "pinned document", PlanProblemThreadDocument},
		{"no end", func(s *Structure) { invoice(s).End = PlanThreadEnd{} }, "end", "when it ends", PlanProblemEndMissing},
		{"standing thread that ends", func(s *Structure) { daily(s).End.Kind = PlanThreadEndsFreely }, "end", "cannot end", PlanProblemEndUnfit},
		{"template that never ends", func(s *Structure) { invoice(s).End = PlanThreadEnd{Kind: PlanThreadEndsNever} }, "end", "cannot end", PlanProblemEndUnfit},
		{"after an answer from nobody", func(s *Structure) { invoice(s).End.Seats = nil }, "end", "waits for", PlanProblemEndAnswerers},
		{"after an answer from an absent owner", func(s *Structure) { invoice(s).End.Owner = true }, "end", "does not take part", PlanProblemEndOwnerAbsent},
		{"owner awaited by a thread that ends freely", func(s *Structure) {
			invoice(s).End = PlanThreadEnd{Kind: PlanThreadEndsFreely, Owner: true}
		}, "end", "waits for", PlanProblemEndAnswerers},
		{"after an answer from an absent seat", func(s *Structure) { invoice(s).End.Seats = []SeatKey{"legal"} }, "end", "wrongly", PlanProblemEndSeatAbsent},
	})
}
