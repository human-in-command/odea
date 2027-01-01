package domain

import (
	"fmt"
	"strings"
)

type ThreadEnding struct {
	Origin    CrewThreadOrigin
	Answers   []CrewAnswer
	IsStopped bool
	IsTold    bool
	Plan      StructurePlan
	Seated    map[SeatKey][]SeatedSession
}

func (ending ThreadEnding) IsAwaited() bool {
	thread := CrewThread{OpenedBy: ending.Origin.OpenedBy, End: ending.Origin.End, Answers: ending.Answers}
	return !ending.IsStopped && thread.End.Kind == PlanThreadEndsAfterAnswer && !thread.isAnswered()
}

func (ending ThreadEnding) FirstHeldAbove() (SeatedSession, bool) {
	for _, seat := range ending.Plan.seatsAbove(ending.Origin.OpenedBy) {
		if session, isHeld := leastBusy(ending.Seated[seat]); isHeld {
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
