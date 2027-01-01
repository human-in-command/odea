package domain

type AskedGesture struct {
	Kind        StructureGestureKind
	Thread      int64
	By          RecordedActor
	Person      int64
	Targets     []RecordedActor
	TargetSeats []SeatKey
	Self        bool
	Named       []RecordedActor
	Seat        SeatKey
	Template    PlanThreadKey
	Run         AskedRun
	Repeats     int64
}

func AskGesture(kind StructureGestureKind, threadID int64, actor Actor) AskedGesture {
	if actor.Kind == ActorOperator || actor.AgentID == 0 {
		return AskedGesture{Kind: kind, Thread: threadID, Person: actor.UserID}
	}
	return AskedGesture{Kind: kind, Thread: threadID, By: RecordedActor{Agent: actor.AgentID, Session: actor.SessionID}}
}

func (asked AskedGesture) Actors() []RecordedActor {
	actors := append([]RecordedActor{asked.By}, asked.Targets...)
	return append(actors, asked.Named...)
}

func (asked AskedGesture) NeedsLevels() bool {
	return asked.Kind == StructureGestureLaunchSession || asked.Kind == StructureGestureChangeLevel
}

func (asked AskedGesture) NeedsOpenThreads() bool {
	return asked.Kind == StructureGestureOpenThread || asked.Kind == StructureGestureReopenThread
}

func (asked AskedGesture) concernsOnlyItsActors() bool {
	isWake := asked.Kind == StructureGestureWake || asked.Kind == StructureGestureAlertAbove
	return asked.Kind == StructureGestureOpenThread || (isWake && (len(asked.Targets) > 0 || asked.Self || len(asked.TargetSeats) > 0))
}
