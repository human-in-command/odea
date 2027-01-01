package domain

type AskedGesture struct {
	Kind    StructureGestureKind
	Thread  int64
	By      RecordedActor
	Targets []RecordedActor
	Named   []RecordedActor
	Seat    SeatKey
	Run     AskedRun
	Repeats int64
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
	return asked.Kind == StructureGestureOpenThread || (isWake && len(asked.Targets) > 0)
}
