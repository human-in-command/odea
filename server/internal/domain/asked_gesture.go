package domain

type AskedGesture struct {
	Kind              StructureGestureKind
	Thread            int64
	By                RecordedActor
	Person            int64
	Machine           int64
	Targets           []RecordedActor
	TargetSeats       []SeatKey
	Self              bool
	Named             []RecordedActor
	Seat              SeatKey
	Template          PlanThreadKey
	Addressed         AddressedSeat
	Run               AskedRun
	DeferUnknownLevel bool
	Repeats           int64
	OpensThread       bool
	IsHandover        bool
	Given             []GivenAgreement
}

func AskGesture(kind StructureGestureKind, threadID int64, actor Actor) AskedGesture {
	isLaunch := kind == StructureGestureLaunchSession || kind == StructureGestureOpenThread
	if isLaunch && actor.Kind == ActorMachine && actor.AgentID == 0 {
		return AskedGesture{Kind: kind, Thread: threadID, Machine: actor.UserID}
	}
	if actor.Kind == ActorOperator || actor.AgentID == 0 {
		return AskedGesture{Kind: kind, Thread: threadID, Person: actor.UserID}
	}
	return AskedGesture{Kind: kind, Thread: threadID, By: RecordedActor{Agent: actor.AgentID, Session: actor.SessionID}}
}

func (asked AskedGesture) isNeverStopped() bool { return asked.Repeats != 0 || asked.IsHandover }

func (asked AskedGesture) Actors() []RecordedActor {
	actors := append([]RecordedActor{asked.By}, asked.Targets...)
	return append(actors, asked.Named...)
}

func (asked AskedGesture) NeedsLevels() bool {
	return asked.Kind == StructureGestureLaunchSession || asked.Kind == StructureGestureChangeLevel
}

func (asked AskedGesture) NeedsOpenThreads() bool {
	return asked.Kind == StructureGestureOpenThread || asked.Kind == StructureGestureReopenThread || asked.OpensThread
}

func (asked AskedGesture) LocksCrew() bool {
	switch asked.Kind {
	case StructureGestureLaunchSession:
		return asked.Repeats == 0
	case StructureGestureOpenThread, StructureGestureReopenThread:
		return true
	default:
		return false
	}
}

func (asked AskedGesture) NeedsAnswersFor(crewID int64, origin CrewThreadOrigin) bool {
	return asked.Kind == StructureGestureCloseThread && origin.CrewID == crewID && origin.End.Kind == PlanThreadEndsAfterAnswer
}

func (asked AskedGesture) concernsOnlyItsActors() bool {
	isWake := asked.Kind == StructureGestureWake || asked.Kind == StructureGestureAlertAbove
	return asked.Kind == StructureGestureOpenThread || (isWake && (len(asked.Targets) > 0 || asked.Self || len(asked.TargetSeats) > 0))
}
