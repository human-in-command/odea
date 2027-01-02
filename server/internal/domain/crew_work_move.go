package domain

import "slices"

func (work CrewWork) comesFromMove(gesture StructureGesture, around GestureSurroundings) bool {
	origin := around.Origin
	if origin.CrewID == 0 {
		return !around.Opener.Since.IsZero() && around.Opener.Since.Before(work.StartedAt)
	}
	if origin.CrewID != work.CrewID || origin.LinkedAt == nil || gesture.Kind == StructureGestureEnterThread {
		return false
	}
	planned := findPlanThread(work.Situation.Plan.Threads, origin.Key)
	author, target := work.Situation.classify(gesture.By), work.Situation.classify(gesture.Target)
	return slices.ContainsFunc(around.Present, func(present GestureActor) bool {
		member := work.Situation.classify(present.memberOf(work.CrewID))
		isConcerned := member.isSame(author) || member.isSame(target)
		return isConcerned && present.Since.Before(*origin.LinkedAt) && !planned.lists(member)
	})
}
