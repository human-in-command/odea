package domain

import (
	"testing"
	"time"
)

func TestOnlyTheGapsOfTheMoveAreCountedApart(t *testing.T) {
	linkedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	before, after := linkedAt.Add(-time.Hour), linkedAt.Add(time.Hour)
	work := observedCrewWork()
	work.StartedAt = linkedAt.Add(-time.Minute)
	linked := CrewThreadOrigin{ThreadID: 9, CrewID: observedCrew, Kind: StructureObjectThread, Key: "daily", LinkedAt: &linkedAt}
	work.Situation.Plan.Threads = []PlanThread{{Key: "daily", Participants: []PlanParticipant{{Party: PlanPartySeat, Seat: "left", Entry: PlanParticipantPresent}}}}
	since := func(actor GestureActor, moment time.Time) GestureActor {
		actor.Since = moment
		return actor
	}
	wake := func(by, target GestureActor) StructureGesture {
		return StructureGesture{Kind: StructureGestureWake, By: by.memberOf(observedCrew), Target: target.memberOf(observedCrew)}
	}
	enter := wake(strangerActor, leftActor)
	enter.Kind = StructureGestureEnterThread
	for name, tc := range map[string]struct {
		gesture StructureGesture
		origin  CrewThreadOrigin
		opened  time.Time
		present []GestureActor
		want    bool
	}{
		"a thread older than the crew":             {wake(leftActor, rightActor), CrewThreadOrigin{}, before, nil, true},
		"a thread opened by the crew at work":      {wake(leftActor, rightActor), CrewThreadOrigin{}, after, nil, false},
		"a thread of unknown age":                  {wake(leftActor, rightActor), CrewThreadOrigin{}, time.Time{}, nil, false},
		"a thread of another crew":                 {wake(leftActor, rightActor), CrewThreadOrigin{CrewID: 41}, before, nil, false},
		"a thread the structure opened":            {wake(strangerActor, leftActor), CrewThreadOrigin{CrewID: observedCrew, Key: "daily"}, before, []GestureActor{since(strangerActor, before)}, false},
		"an unforeseen author there before":        {wake(strangerActor, leftActor), linked, before, []GestureActor{since(strangerActor, before)}, true},
		"an unforeseen target there before":        {wake(leftActor, guestActor), linked, before, []GestureActor{since(leftActor, before), since(guestActor, before)}, true},
		"an unforeseen author who came after":      {wake(strangerActor, leftActor), linked, before, []GestureActor{since(strangerActor, after)}, false},
		"a foreseen author beside an old guest":    {wake(leftActor, rightActor), linked, before, []GestureActor{since(leftActor, before), since(guestActor, before)}, false},
		"somebody brought in by an old unforeseen": {enter, linked, before, []GestureActor{since(strangerActor, before)}, false},
	} {
		around := GestureSurroundings{Origin: tc.origin, Opener: GestureActor{Since: tc.opened}, Present: tc.present}
		if got := work.comesFromMove(tc.gesture, around); got != tc.want {
			t.Errorf("%s: due to the move %v, want %v", name, got, tc.want)
		}
	}
}

func TestAnObservationSaysWhenItComesFromTheMove(t *testing.T) {
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	work := observedCrewWork()
	work.StartedAt = start
	asked := AskedGesture{Kind: StructureGestureRenameThread, Thread: 9, By: helperActor.Asked}
	for name, tc := range map[string]struct {
		opened time.Time
		want   bool
	}{"an older thread": {start.Add(-time.Hour), true}, "a newer thread": {start.Add(time.Hour), false}} {
		opener := leftActor
		opener.Since = tc.opened
		around := GestureSurroundings{Asked: []GestureActor{helperActor}, Present: []GestureActor{helperActor}, Opener: opener}
		if got := work.Observe(asked, around); len(got) != 1 || got[0].IsFromMove != tc.want {
			t.Errorf("%s: %+v, want due to the move %v", name, got, tc.want)
		}
	}
	yes := AskedGesture{Kind: StructureGestureLeaveThread, Thread: 9, By: leftActor.Asked}
	opener := leftActor
	opener.Since = start.Add(-time.Hour)
	around := GestureSurroundings{Asked: []GestureActor{leftActor}, Present: []GestureActor{leftActor, topActor}, Opener: opener}
	if got := work.Observe(yes, around); len(got) != 1 || got[0].IsFromMove {
		t.Errorf("a foreseen gesture is a gap of the move: %+v", got)
	}
}

func TestWhoWasThereBeforeTheLinkStaysFreeWhereTheCrewBlocks(t *testing.T) {
	linkedAt := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	work := observedCrewWork()
	work.Mode = CrewBlocks
	work.Situation.Plan.Threads = []PlanThread{standingThread("daily", presentSeat("left"))}
	relay := strangerActor
	relay.Asked = RecordedActor{Agent: strangerActor.Asked.Agent, Session: 900}
	relay.Session = relay.Asked.Session
	for name, tc := range map[string]struct {
		author    GestureActor
		present   []GestureActor
		isStopped bool
	}{
		"an agent the plan does not foresee": {strangerActor, []GestureActor{leftActor, strangerActor}, false},
		"the relay of this agent":            {relay, []GestureActor{leftActor, relay}, false},
		"a guest":                            {guestActor, []GestureActor{leftActor, guestActor}, false},
		"an agent who was not there":         {strangerActor, []GestureActor{leftActor}, true},
	} {
		around := GestureSurroundings{
			Asked: []GestureActor{leftActor, tc.author}, Present: tc.present, Opener: GestureActor{Since: linkedAt.Add(-time.Hour)},
			Origin: CrewThreadOrigin{ThreadID: 9, CrewID: observedCrew, Kind: StructureObjectThread, Key: "daily", LinkedAt: &linkedAt, IsKept: true}.PlannedIn(work.Situation.Plan),
		}
		asked := AskedGesture{Kind: StructureGestureEnterThread, Thread: 9, By: tc.author.Asked}
		if stopped := work.Settle(asked, around); (stopped != nil) != tc.isStopped {
			t.Errorf("%s writes: stopped %+v, want %v", name, stopped, tc.isStopped)
		}
		asked.Kind, asked.Targets = StructureGestureWake, []RecordedActor{leftActor.Asked}
		if stopped := work.Settle(asked, around); (stopped != nil) != tc.isStopped {
			t.Errorf("%s asks a seat: stopped %+v, want %v", name, stopped, tc.isStopped)
		}
	}
}
