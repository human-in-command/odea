package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

type ThreadEnding struct {
	Origin    CrewThreadOrigin
	Answers   []CrewAnswer
	IsStopped bool
	IsTold    bool
	Plan      StructurePlan
	Seated    map[SeatKey][]SeatedSession

	IsForOutside bool
}

func (ending ThreadEnding) IsAwaited() bool {
	thread := CrewThread{OpenedBy: ending.Origin.OpenedBy, End: ending.Origin.End, Answers: ending.Answers}
	return !ending.IsStopped && thread.End.Kind == PlanThreadEndsAfterAnswer && !thread.isAnswered()
}

func (ending ThreadEnding) FirstHeldAbove() (SeatedSession, bool) {
	for _, seat := range ending.Plan.seatsAbove(ending.Origin.OpenedBy) {
		awake := slices.DeleteFunc(slices.Clone(ending.Seated[seat]), func(session SeatedSession) bool { return session.IsAway })
		if session, isHeld := leastBusy(awake); isHeld {
			return session, true
		}
	}
	return SeatedSession{}, false
}

func (ending ThreadEnding) AwaitedLine() string {
	awaited := strings.Join(ending.Origin.End.awaitedBy(ending.Origin.OpenedBy), " or ")
	if awaited == "" {
		return fmt.Sprintf("Thread #%d is quiet and stays open: it waits for an answer that no one else can give, so only the owner closes it.", ending.Origin.ThreadID)
	}
	return fmt.Sprintf("Thread #%d is quiet and stays open: it still waits for an answer from %s.", ending.Origin.ThreadID, awaited)
}

func (ending ThreadEnding) LineToSessionAbove() string {
	if ending.IsForOutside {
		return ending.AwaitedLine() + outsideIsInformation
	}
	return ending.AwaitedLine()
}

func (ending ThreadEnding) LineInThread() string {
	if ending.IsForOutside {
		return fmt.Sprintf("Thread #%d is quiet and stays open: it still waits for an answer.", ending.Origin.ThreadID)
	}
	return ending.AwaitedLine()
}

func (ending ThreadEnding) AnswerMissing() AnswerMissingEvent {
	missing := AnswerMissingEvent{ThreadID: ending.Origin.ThreadID, OwnerAwaited: ending.Origin.End.Owner}
	if ending.IsForOutside {
		return missing
	}
	for _, key := range ending.Origin.End.Seats {
		if key == ending.Origin.OpenedBy {
			continue
		}
		seat, _ := ending.Plan.seat(key)
		missing.Seats = append(missing.Seats, cmp.Or(seat.Name, string(key)))
	}
	return missing
}
