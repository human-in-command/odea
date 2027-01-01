package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"
)

type replayThread struct {
	id           int64
	key          PlanThreadKey
	isClassified bool
	isLiaison    bool
	isOpen       bool
	closedAt     time.Time
	openedBy     SeatKey
	present      []replayPresence
	requests     []RecordedRequest
	gestures     int
}

type replayPresence struct {
	member  CrewMember
	entered time.Time
}

func (presence replayPresence) isPresent(lineages replayLineages, moment time.Time) bool {
	lineage := lineages.byID[presence.member.Lineage]
	return lineage == nil || lineage.isStillPresent(presence.entered, moment)
}

type replayThreads map[int64]*replayThread

func newReplayThreads(activity RecordedActivity, mapping StructureReplayMapping) replayThreads {
	threads := replayThreads{}
	for _, recorded := range activity.Threads {
		key, isClassified := mapping.Threads[recorded.ID]
		threads[recorded.ID] = &replayThread{
			id: recorded.ID, key: key, isClassified: isClassified && !recorded.IsLiaison, isLiaison: recorded.IsLiaison,
		}
	}
	for _, request := range activity.Requests {
		if thread := threads[request.Thread]; thread != nil {
			thread.requests = append(thread.requests, request)
		}
	}
	return threads
}

func (threads replayThreads) checkMapped(mapping StructureReplayMapping) *Refusal {
	for _, id := range slices.Sorted(maps.Keys(mapping.Threads)) {
		switch thread := threads[id]; {
		case thread == nil:
			return mappingRefusal(fmt.Sprintf("Thread %d was not active in this period, or the owner of these sessions takes no part in it.", id))
		case thread.isLiaison:
			return mappingRefusal(fmt.Sprintf("Thread %d was opened by Odea for an announcement: the structure does not rule it.", id))
		}
	}
	return nil
}

func (thread *replayThread) holds(lineage *replayLineage, moment time.Time) bool {
	return slices.ContainsFunc(thread.present, func(presence replayPresence) bool {
		return presence.member.Lineage == lineage.id && lineage.isStillPresent(presence.entered, moment)
	})
}

func (threads replayThreads) apply(gesture RecordedGesture, lineages replayLineages) {
	thread := threads[gesture.Thread]
	if thread == nil {
		return
	}
	switch gesture.Kind {
	case StructureGestureOpenThread:
		thread.isOpen = true
		thread.openedBy = lineages.baseSeat(lineages.identify(gesture.By, nil, gesture.At).Lineage)
		for _, named := range gesture.Named {
			thread.enter(lineages.identify(named, nil, gesture.At), gesture.At)
		}
	case StructureGestureReopenThread:
		thread.isOpen = true
	case StructureGestureCloseThread:
		thread.isOpen, thread.closedAt = false, gesture.At
	case StructureGestureEnterThread:
		thread.enter(lineages.identify(gesture.Target, nil, gesture.At), gesture.At)
	case StructureGestureLeaveThread:
		leaving := lineages.identify(gesture.Target, thread, gesture.At)
		thread.leave(leaving)
	case StructureGestureLaunchSession, StructureGestureQuestionOwner, StructureGestureWake,
		StructureGestureRenameThread, StructureGestureChangeLevel, StructureGestureReply, StructureGestureAlertAbove:
	}
}

func (thread *replayThread) enter(member CrewMember, moment time.Time) {
	if member != (CrewMember{}) {
		thread.leave(member)
		thread.present = append(thread.present, replayPresence{member, moment})
	}
}

func (thread *replayThread) leave(member CrewMember) {
	thread.present = slices.DeleteFunc(thread.present, func(presence replayPresence) bool { return member.isSame(presence.member) })
}

func (thread *replayThread) asCrewThread(plan StructurePlan, lineages replayLineages, moment time.Time) CrewThread {
	crewThread := CrewThread{ID: thread.id, Key: thread.key, OpenedBy: thread.openedBy, End: PlanThreadEnd{Kind: PlanThreadEndsFreely}}
	if findPlanThread(plan.Threads, thread.key).Key != "" {
		crewThread.OpenedBy, crewThread.End = "", PlanThreadEnd{Kind: PlanThreadEndsNever}
	} else if template := findPlanThread(plan.Templates, thread.key); template.Key != "" {
		crewThread.End = template.End
	}
	for _, presence := range thread.present {
		if presence.isPresent(lineages, moment) {
			crewThread.Present = append(crewThread.Present, presence.member)
		}
	}
	return crewThread
}

func (thread *replayThread) answersAt(lineages replayLineages, moment time.Time) []CrewAnswer {
	var answers []CrewAnswer
	for _, request := range thread.requests {
		if request.AnsweredAt == nil || request.AnsweredAt.After(moment) {
			continue
		}
		asked := lineages.identify(request.Asked, thread, request.AskedAt)
		answers = append(answers, CrewAnswer{Asked: asked, By: asked, IsAutomatic: request.IsAutomatic})
	}
	return answers
}

func openThreadsAt(ruled []*replayThread, plan StructurePlan, lineages replayLineages, moment time.Time) []CrewThread {
	var open []CrewThread
	for _, thread := range ruled {
		if thread.isOpen {
			open = append(open, thread.asCrewThread(plan, lineages, moment))
		}
	}
	return open
}

func (threads replayThreads) ruled() []*replayThread {
	ruled := slices.Collect(maps.Values(threads))
	ruled = slices.DeleteFunc(ruled, func(thread *replayThread) bool { return !thread.isClassified })
	slices.SortFunc(ruled, func(left, right *replayThread) int { return cmp.Compare(left.id, right.id) })
	return ruled
}

func (threads replayThreads) apart(since time.Time) (unclassified, liaison []StructureReplayThread) {
	for _, thread := range threads {
		if thread.isClassified || (!thread.isOpen && thread.closedAt.Before(since)) {
			continue
		}
		listed := StructureReplayThread{Thread: thread.id, OpenedBy: thread.openedBy, Gestures: thread.gestures}
		if thread.isLiaison {
			liaison = append(liaison, listed)
		} else {
			unclassified = append(unclassified, listed)
		}
	}
	byGestures := func(left, right StructureReplayThread) int {
		return cmp.Or(cmp.Compare(right.Gestures, left.Gestures), cmp.Compare(left.Thread, right.Thread))
	}
	slices.SortFunc(unclassified, byGestures)
	slices.SortFunc(liaison, byGestures)
	return unclassified, liaison
}
