package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type replayPeriod struct {
	asked time.Time
	start time.Time
	end   time.Time
}

func (period replayPeriod) isOver(moment time.Time) bool {
	return !period.end.IsZero() && !moment.Before(period.end)
}

func replayPeriods(relays []RecordedSession, launches map[int64]time.Time) []replayPeriod {
	var periods []replayPeriod
	for index, relay := range relays {
		if index == 0 || isReplayBreak(relays[index-1], relay) {
			asked := relay.askedAt(launches)
			if index > 0 && asked.Before(*relays[index-1].EndedAt) {
				asked = *relays[index-1].EndedAt
			}
			periods = append(periods, replayPeriod{asked: asked, start: relay.StartedAt})
		}
		current := &periods[len(periods)-1]
		current.end = time.Time{}
		if relay.EndedAt != nil && !relay.IsAsleep {
			current.end = *relay.EndedAt
		}
	}
	return periods
}

func isReplayBreak(before, after RecordedSession) bool {
	isContinued := before.IsAsleep || before.HasRelay || slices.Contains([]SessionEndReason{apiv3.SessionEndHandoff, apiv3.SessionEndHibernated}, before.EndReason)
	return before.EndedAt != nil && !isContinued && after.StartedAt.After(*before.EndedAt)
}

func (session RecordedSession) askedAt(launches map[int64]time.Time) time.Time {
	asked := session.StartedAt
	for _, moment := range []time.Time{session.AskedAt, launches[session.ID]} {
		if !moment.IsZero() && moment.Before(asked) {
			asked = moment
		}
	}
	return asked
}

func replayLaunchMoments(gestures []RecordedGesture) map[int64]time.Time {
	moments := map[int64]time.Time{}
	for _, gesture := range gestures {
		if gesture.Kind != StructureGestureLaunchSession || gesture.Target.Session == 0 {
			continue
		}
		if known, isKnown := moments[gesture.Target.Session]; !isKnown || gesture.At.Before(known) {
			moments[gesture.Target.Session] = gesture.At
		}
	}
	return moments
}
