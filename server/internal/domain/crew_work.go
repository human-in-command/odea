package domain

import (
	"cmp"
	"slices"
	"time"
)

type CrewWork struct {
	CrewID         int64
	StructureID    int64
	Version        int
	Mode           CrewMode
	IsValidated    bool
	Situation      CrewSituation
	Choices        []LevelModelChoice
	RepeatedSeat   SeatKey
	StartedAt      time.Time
	Answers        []CrewAnswer
	IsRemoved      bool
	WaitingRemoval bool
}

func (work *CrewWork) PlaceOpenThreads(origins []CrewThreadOrigin, openingID int64) {
	for _, origin := range origins {
		if origin.ThreadID == openingID {
			continue
		}
		index := slices.IndexFunc(work.Situation.Threads, func(thread CrewThread) bool { return thread.ID == origin.ThreadID })
		if index < 0 {
			work.Situation.Threads = append(work.Situation.Threads, origin.crewThread())
			continue
		}
		work.Situation.Threads[index] = origin.crewThread()
	}
}

func (work CrewWork) Observe(asked AskedGesture, around GestureSurroundings) []StructureObservation {
	if asked.OpensThread {
		return nil
	}
	return work.answers(asked, around)
}

func (work CrewWork) answers(asked AskedGesture, around GestureSurroundings) []StructureObservation {
	var observed []StructureObservation
	isAgreed := work.isAgreed(asked, around)
	for _, gesture := range work.gesturesOf(asked, around) {
		answer := JudgeStructureGesture(work.situation(), gesture)
		isMadeOnAgreement := isAgreed && answer.Verdict == StructureVerdictAgreement
		if answer.Reason == StructureReasonNotConcerned || isMadeOnAgreement {
			continue
		}
		author := work.Situation.classify(gesture.By)
		observed = append(observed, StructureObservation{
			CrewID: work.CrewID, StructureID: work.StructureID, Version: work.Version,
			Gesture: gesture.Kind, Verdict: answer.Verdict, Reason: answer.Reason, Ground: answer.Ground,
			AuthorParty: author.Party, AuthorSeat: work.Situation.baseSeat(author), AuthorLineage: author.Lineage,
			ThreadID:   asked.Thread,
			IsFromMove: answer.Verdict != StructureVerdictYes && answer.Ground.Thread != "" && work.comesFromMove(gesture, around),
		})
	}
	return observed
}

func (work CrewWork) Judge(asked AskedGesture, around GestureSurroundings) StructureAnswer {
	if work.Mode != CrewBlocks || asked.isNeverStopped() {
		return allowGesture(StructureReasonNotConcerned)
	}
	return work.judgeBlocking(asked, around)
}

func (work CrewWork) judgeBlocking(asked AskedGesture, around GestureSurroundings) StructureAnswer {
	return JudgeStructureGestures(work.situation(), work.gesturesOf(asked, around))
}

func (work CrewWork) gesturesOf(asked AskedGesture, around GestureSurroundings) []StructureGesture {
	gesture := StructureGesture{
		Kind: asked.Kind, By: around.author(asked, work.CrewID), Thread: around.threadSeenBy(work.CrewID, asked.Thread),
	}
	gesture.Thread.Answers = work.Answers
	switch asked.Kind {
	case StructureGestureOpenThread:
		for _, named := range asked.Named {
			gesture.Named = append(gesture.Named, around.find(named).memberOf(work.CrewID))
		}
		gesture.Template, gesture.Thread = gesture.Thread.Key, CrewThread{}
		switch {
		case work.Situation.baseSeat(gesture.By) != "":
			gesture.Template = cmp.Or(asked.Template, gesture.Template)
		case asked.Addressed.CrewID == work.CrewID:
			gesture.Named, gesture.Target = nil, CrewMember{Party: PlanPartySeat, Seat: asked.Addressed.Key}
		default:
			gesture.Target = work.Situation.Plan.seatAskedToOpen(gesture.Named)
		}
		return []StructureGesture{gesture}
	case StructureGestureLaunchSession:
		return work.launching(asked, gesture)
	case StructureGestureChangeLevel:
		return work.changingLevel(asked, around, gesture)
	case StructureGestureEnterThread, StructureGestureLeaveThread, StructureGestureQuestionOwner, StructureGestureCloseThread,
		StructureGestureWake, StructureGestureRenameThread, StructureGestureReopenThread, StructureGestureReply, StructureGestureAlertAbove:
	}
	if asked.Kind == StructureGestureWake {
		if asked.Self {
			gesture.Self = true
			gesture.Target = gesture.By
			return []StructureGesture{gesture}
		}
		if len(asked.TargetSeats) > 0 {
			gestures := make([]StructureGesture, 0, len(asked.TargetSeats))
			for _, seat := range asked.TargetSeats {
				gesture.Target = CrewMember{Party: PlanPartySeat, Seat: seat}
				gestures = append(gestures, work.named(gesture))
			}
			return gestures
		}
	}
	if len(asked.Targets) == 0 {
		return []StructureGesture{gesture}
	}
	gestures := make([]StructureGesture, 0, len(asked.Targets))
	for _, target := range asked.Targets {
		gesture.Target = around.find(target).memberOf(work.CrewID)
		gestures = append(gestures, work.named(gesture))
	}
	return gestures
}

func (work CrewWork) named(gesture StructureGesture) StructureGesture {
	isWake := gesture.Kind == StructureGestureWake || gesture.Kind == StructureGestureAlertAbove
	switch {
	case isWake && gesture.Target.Party == PlanPartyOwner && gesture.Target.Account == work.Situation.Owner:
		gesture.Kind, gesture.Target = StructureGestureQuestionOwner, CrewMember{}
	case gesture.Kind == StructureGestureAlertAbove && !work.Situation.alertsAbove(gesture):
		gesture.Kind = StructureGestureWake
	}
	return gesture
}

func (work CrewWork) launching(asked AskedGesture, launch StructureGesture) []StructureGesture {
	launched := CrewMember{Party: PlanPartyOwnerAgents, Account: work.Situation.Owner}
	entry := StructureGesture{Kind: StructureGestureEnterThread, By: launch.By, Thread: launch.Thread}
	launch.Thread, launch.Level, launch.DeferUnknownLevel = CrewThread{}, asked.Run.levelWith(work.Choices), asked.DeferUnknownLevel
	isOurs := work.Situation.baseSeat(launch.By) != "" || work.RepeatedSeat != ""
	if seat := cmp.Or(asked.Seat, work.RepeatedSeat); isOurs && seat != "" {
		launched = CrewMember{Party: PlanPartySeat, Seat: seat}
		launch.Target = launched
	}
	entry.Target = launched
	var gestures []StructureGesture
	if asked.OpensThread && isOurs {
		opening := StructureGesture{Kind: StructureGestureOpenThread, By: launch.By}
		entry.Thread = CrewThread{
			OpenedBy: work.Situation.baseSeat(launch.By), End: PlanThreadEnd{Kind: PlanThreadEndsFreely}, Present: []CrewMember{launch.By},
		}
		gestures = append(gestures, opening)
	}
	if isOurs {
		gestures = append(gestures, launch)
	}
	if entry.Thread.isNamed() {
		gestures = append(gestures, entry)
	}
	return gestures
}

func (work CrewWork) changingLevel(asked AskedGesture, around GestureSurroundings, change StructureGesture) []StructureGesture {
	var changes []StructureGesture
	change.Thread, change.Level = CrewThread{}, asked.Run.levelWith(work.Choices)
	for _, target := range asked.Targets {
		change.Target = around.find(target).memberOf(work.CrewID)
		if work.Situation.session(change.Target.Lineage).Level != change.Level {
			changes = append(changes, change)
		}
	}
	return changes
}

func (plan StructurePlan) seatAskedToOpen(named []CrewMember) CrewMember {
	asked := CrewMember{}
	for _, member := range named {
		seat, known := plan.seat(member.Seat)
		if known && (asked.Seat == "" || seat.Above == "") {
			asked = CrewMember{Party: PlanPartySeat, Seat: member.Seat}
		}
	}
	return asked
}

func (work CrewWork) situation() CrewSituation {
	situation := work.Situation
	situation.CrewID = work.CrewID
	return situation
}
