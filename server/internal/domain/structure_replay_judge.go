package domain

import (
	"slices"
	"time"
)

type structureReplay struct {
	plan     StructurePlan
	owner    int64
	lineages replayLineages
	threads  replayThreads
	ruled    []*replayThread
	tally    replayTally
	gaps     map[StructureReplayGap]int
}

func (replay structureReplay) judge(recorded RecordedGesture) {
	thread := replay.threads[recorded.Thread]
	author := replay.lineages.identify(recorded.By, thread, recorded.At)
	if recorded.IsAutomatic || replay.isOwner(author) || replay.isAfterItsEnd(author, recorded.At) {
		return
	}
	isOfThread := !slices.Contains([]StructureGestureKind{
		StructureGestureLaunchSession, StructureGestureQuestionOwner, StructureGestureChangeLevel,
	}, recorded.Kind)
	if isOfThread && thread == nil {
		return
	}
	if isOfThread && !thread.isClassified {
		thread.gestures++
		return
	}
	target := replay.lineages.identify(recorded.Target, thread, recorded.At)
	isTargetNamed := recorded.Target != (RecordedActor{}) || needsTarget(recorded.Kind)
	switch {
	case author == (CrewMember{}):
		replay.gaps[StructureReplayGap{Gesture: recorded.Kind, Cause: StructureReplayAuthorUnknown}]++
		return
	case isTargetNamed && target == (CrewMember{}):
		replay.gaps[StructureReplayGap{Gesture: recorded.Kind, Cause: StructureReplayTargetUnknown}]++
		return
	}
	launched := int64(0)
	if recorded.Kind == StructureGestureLaunchSession {
		launched = target.Lineage
	}
	situation := CrewSituation{
		Plan: replay.plan, Owner: replay.owner,
		Sessions: replay.lineages.sessionsAt(recorded.At, launched),
		Threads:  openThreadsAt(replay.ruled, replay.plan, replay.lineages, recorded.At),
	}
	gestures := replay.gesturesOf(recorded, author, target, thread)
	if len(gestures) == 0 {
		return
	}
	replay.tally.add(recorded, JudgeStructureGestures(situation, gestures))
}

func needsTarget(kind StructureGestureKind) bool {
	return slices.Contains([]StructureGestureKind{
		StructureGestureLaunchSession, StructureGestureEnterThread, StructureGestureLeaveThread, StructureGestureChangeLevel,
	}, kind)
}

func (replay structureReplay) isOwner(member CrewMember) bool {
	return member.Party == PlanPartyOwner && member.Account == replay.owner
}

func (replay structureReplay) isAfterItsEnd(member CrewMember, moment time.Time) bool {
	lineage := replay.lineages.byID[member.Lineage]
	return lineage != nil && !lineage.isAlive(moment)
}

func (replay structureReplay) gesturesOf(recorded RecordedGesture, author, target CrewMember, thread *replayThread) []StructureGesture {
	gesture := StructureGesture{Kind: recorded.Kind, By: author, Target: target, Level: recorded.Level}
	if thread != nil && thread.isClassified {
		gesture.Thread = thread.asCrewThread(replay.plan, replay.lineages, recorded.At)
		gesture.Thread.Answers = thread.answersAt(replay.lineages, recorded.At)
	}
	switch recorded.Kind {
	case StructureGestureOpenThread:
		return replay.opening(recorded, gesture)
	case StructureGestureLaunchSession:
		return replay.launching(recorded, gesture)
	case StructureGestureQuestionOwner:
		if replay.lineages.baseSeat(author.Lineage) == "" || !replay.isOwner(target) {
			return nil
		}
		gesture.Target, gesture.Thread = CrewMember{}, CrewThread{}
	case StructureGestureChangeLevel:
		lineage := replay.lineages.byID[target.Lineage]
		if lineage == nil || replay.lineages.baseSeat(target.Lineage) == "" || lineage.relayAt(recorded.At).Level == recorded.Level {
			return nil
		}
		gesture.Thread = CrewThread{}
	case StructureGestureEnterThread, StructureGestureLeaveThread, StructureGestureCloseThread, StructureGestureWake,
		StructureGestureRenameThread, StructureGestureReopenThread, StructureGestureReply, StructureGestureAlertAbove:
	}
	return []StructureGesture{gesture}
}

func (replay structureReplay) opening(recorded RecordedGesture, gesture StructureGesture) []StructureGesture {
	if gesture.Thread.isStanding() {
		return nil
	}
	gesture.Template, gesture.Thread = gesture.Thread.Key, CrewThread{}
	for _, named := range recorded.Named {
		member := replay.lineages.identify(named, nil, recorded.At)
		gesture.Named = append(gesture.Named, member)
		seat, known := replay.plan.seat(member.Seat)
		isTop := known && seat.Above == ""
		if replay.lineages.baseSeat(gesture.By.Lineage) == "" && known && (gesture.Target.Seat == "" || isTop) {
			gesture.Target = CrewMember{Party: PlanPartySeat, Seat: member.Seat}
		}
	}
	return []StructureGesture{gesture}
}

func (replay structureReplay) launching(recorded RecordedGesture, launch StructureGesture) []StructureGesture {
	launched := launch.Target
	if replay.lineages.baseSeat(launch.By.Lineage) == "" && launched.Seat == "" {
		return nil
	}
	if lineage := replay.lineages.byID[launched.Lineage]; lineage != nil && lineage.relays[0].Level != "" {
		launch.Level = lineage.relays[0].Level
	}
	entry := StructureGesture{Kind: StructureGestureEnterThread, By: launch.By, Target: launched, Thread: launch.Thread}
	launch.Target, launch.Thread = CrewMember{}, CrewThread{}
	if launched.Seat != "" {
		launch.Target = CrewMember{Party: PlanPartySeat, Seat: launched.Seat}
	}
	if !entry.Thread.isNamed() {
		return []StructureGesture{launch}
	}
	return []StructureGesture{launch, entry}
}
