package domain

import (
	"cmp"
	"slices"
	"time"
)

const (
	attentionRepeatCount      = 3
	attentionRepeatWindow     = 7 * 24 * time.Hour
	attentionHandoffWaitAfter = time.Hour
)

func (facts AttentionFacts) Attention(now time.Time) []Attention {
	if facts.Crew.RemovedAt != nil {
		return nil
	}
	found := facts.seatAttention()
	found = append(found, facts.lateRequests(now)...)
	found = append(found, facts.lateAgreements(now)...)
	found = append(found, facts.repeatedGestures(now)...)
	found = append(found, facts.crowdedThreads()...)
	found = append(found, facts.waitingHandoffs(now)...)
	found = append(found, facts.pausedSeats()...)
	for index := range found {
		found[index].CrewID, found[index].CrewName = facts.Crew.ID, facts.Crew.Name
	}
	slices.SortFunc(found, func(left, right Attention) int {
		return cmp.Or(left.Since.Compare(right.Since), cmp.Compare(left.Kind, right.Kind), cmp.Compare(left.Seat, right.Seat),
			cmp.Compare(left.ThreadID, right.ThreadID), cmp.Compare(left.MessageID, right.MessageID),
			cmp.Compare(left.AgreementID, right.AgreementID), cmp.Compare(left.Gesture, right.Gesture),
			cmp.Compare(left.Constraint, right.Constraint), cmp.Compare(left.WaitCause, right.WaitCause))
	})
	return found
}

func (facts AttentionFacts) seatAttention() []Attention {
	var found []Attention
	for _, seat := range facts.Plan.Seats {
		holders, lostAt, lastEnd := facts.holdersOf(seat.Key)
		if holders > 0 {
			if overloaded, isOverloaded := facts.overloadOf(seat, holders); isOverloaded {
				found = append(found, overloaded)
			}
			continue
		}
		if since, isMissed := facts.missedSince(seat, lostAt, lastEnd); isMissed {
			found = append(found, Attention{Kind: AttentionSeatEmpty, NextStep: AttentionPlaceSession, Since: since, Seat: seat.Key})
		}
	}
	return found
}

func (facts AttentionFacts) holdersOf(key SeatKey) (int, time.Time, SeatHoldEnd) {
	holders, lostAt, lastEnd := 0, time.Time{}, SeatHoldEnd("")
	for _, hold := range facts.Holds {
		switch {
		case hold.Seat != key:
		case hold.EndedAt == nil:
			holders++
		case hold.EndedAt.After(lostAt) || (!lostAt.IsZero() && hold.EndedAt.Equal(lostAt)):
			lostAt = *hold.EndedAt
			lastEnd = hold.End
		}
	}
	return holders, lostAt, lastEnd
}

func (facts AttentionFacts) missedSince(seat Seat, lostAt time.Time, lastEnd SeatHoldEnd) (time.Time, bool) {
	var left []time.Time
	for _, request := range facts.LeftRequests {
		if request.Seat == seat.Key {
			left = append(left, request.At)
		}
	}
	if len(left) > 0 {
		return slices.MinFunc(left, time.Time.Compare), true
	}
	var awaited []time.Time
	for _, agreement := range facts.Agreements {
		if agreement.State == CrewAgreementPending && agreement.Approver.Seat == seat.Key {
			awaited = append(awaited, agreement.CreatedAt)
		}
	}
	if len(awaited) > 0 {
		return slices.MinFunc(awaited, time.Time.Compare), true
	}
	if lostAt.IsZero() {
		return facts.Crew.CreatedAt, true
	}
	if lastEnd == SeatHoldLaunchFailed || seat.SessionsEnd != SeatSessionEndsWhenDelivered {
		return lostAt, true
	}
	return time.Time{}, false
}

func (facts AttentionFacts) overloadOf(seat Seat, holders int) (Attention, bool) {
	if seat.ReinforceAt == nil {
		return Attention{}, false
	}
	var asked []time.Time
	for _, request := range facts.Requests {
		if request.Seat == seat.Key && !request.WaitsOwner {
			asked = append(asked, request.At)
		}
	}
	bearable := *seat.ReinforceAt * holders
	if len(asked) <= bearable {
		return Attention{}, false
	}
	slices.SortFunc(asked, time.Time.Compare)
	next := AttentionChangeStructure
	if seat.HeldBy.HasRoom(holders) && facts.hasRoomAbove(seat.Key) {
		next = AttentionLaunchSession
	}
	return Attention{Kind: AttentionSeatOverloaded, NextStep: next, Since: asked[bearable], Seat: seat.Key, Count: len(asked)}, true
}

func (facts AttentionFacts) hasRoomAbove(key SeatKey) bool {
	situation := facts.Work.Situation
	situation.Plan = facts.Plan
	_, isReached := situation.sessionsUnderLimit(CrewMember{}, facts.Plan.seatsAbove(key))
	return !isReached
}

func (facts AttentionFacts) lateRequests(now time.Time) []Attention {
	var found []Attention
	for _, request := range facts.Requests {
		seat, planned := facts.Plan.SeatOf(request.Seat)
		if !planned || request.WaitsOwner {
			continue
		}
		due := request.At.Add(time.Duration(seat.AnswerWithin))
		if request.StartedAt != nil && request.ETAMinutes != nil {
			due = request.StartedAt.Add(time.Duration(*request.ETAMinutes) * time.Minute)
		}
		if now.After(due) {
			found = append(found, Attention{Kind: AttentionRequestLate, NextStep: AttentionOpenThread, Since: due,
				Seat: seat.Key, ThreadID: request.ThreadID, MessageID: request.MessageID})
		}
	}
	return found
}

func (facts AttentionFacts) lateAgreements(now time.Time) []Attention {
	var found []Attention
	work := facts.Work
	work.Situation.Plan = facts.Plan
	for _, agreement := range facts.Agreements {
		approver := work.ApproverOf(agreement)
		seat, planned := facts.Plan.SeatOf(approver.Seat)
		if !planned || approver.Party != PlanPartySeat || agreement.State != CrewAgreementPending {
			continue
		}
		if due := agreement.CreatedAt.Add(time.Duration(seat.AnswerWithin)); now.After(due) {
			found = append(found, Attention{Kind: AttentionAgreementLate, NextStep: AttentionAnswerAgreement, Since: due,
				Seat: seat.Key, ThreadID: agreement.Thread, AgreementID: agreement.ID})
		}
	}
	return found
}

func (facts AttentionFacts) repeatedGestures(now time.Time) []Attention {
	type repeated struct {
		gesture    StructureGestureKind
		author     SeatKey
		constraint string
	}
	seen := map[repeated]Attention{}
	for _, observation := range facts.Observations {
		if observation.Verdict == StructureVerdictYes || observation.StructureID != facts.Crew.StructureID ||
			observation.Version != facts.Crew.Version ||
			now.Sub(observation.At) > attentionRepeatWindow {
			continue
		}
		key := repeated{observation.Gesture, observation.AuthorSeat, observation.Ground.Constraint()}
		series := seen[key]
		if series.Count == 0 || observation.At.Before(series.Since) {
			series.Since = observation.At
		}
		series.Count++
		seen[key] = series
	}
	var found []Attention
	for key, series := range seen {
		if series.Count < attentionRepeatCount {
			continue
		}
		series.Kind, series.NextStep = AttentionGestureRepeated, AttentionChangeStructure
		series.Seat, series.Gesture, series.Constraint = key.author, key.gesture, key.constraint
		found = append(found, series)
	}
	return found
}

func (facts AttentionFacts) crowdedThreads() []Attention {
	var found []Attention
	for _, thread := range facts.Threads {
		unforeseen := facts.Plan.unforeseenListeners(thread)
		if len(unforeseen) == 0 {
			continue
		}
		found = append(found, Attention{Kind: AttentionThreadCrowded, NextStep: AttentionOpenThread,
			Since: slices.MinFunc(unforeseen, time.Time.Compare), ThreadID: thread.ID, Count: thread.sessions()})
	}
	return found
}

func (thread AttentionThread) sessions() int {
	listening := 0
	for _, listener := range thread.Listeners {
		if listener.Party != PlanPartyOwner {
			listening++
		}
	}
	return listening
}

func (plan StructurePlan) unforeseenListeners(thread AttentionThread) []time.Time {
	index := slices.IndexFunc(plan.Threads, func(planned PlanThread) bool { return planned.Key == thread.Key })
	if index < 0 {
		return nil
	}
	listeners := slices.SortedStableFunc(slices.Values(thread.Listeners), func(left, right AttentionListener) int {
		return left.At.Compare(right.At)
	})
	taken := map[SeatKey]int{}
	var unforeseen []time.Time
	for _, listener := range listeners {
		isListed := slices.ContainsFunc(plan.Threads[index].Participants, func(participant PlanParticipant) bool {
			return participant.Party == listener.Party && participant.Seat == listener.Seat
		})
		switch {
		case listener.Party == PlanPartyOwner:
		case !isListed:
			if !listener.WasThereBefore {
				unforeseen = append(unforeseen, listener.At)
			}
		case listener.Party == PlanPartySeat:
			taken[listener.Seat]++
			if seat, planned := plan.SeatOf(listener.Seat); planned && !listener.WasThereBefore && !seat.HeldBy.Unlimited && taken[listener.Seat] > seat.HeldBy.AtMost {
				unforeseen = append(unforeseen, listener.At)
			}
		}
	}
	return unforeseen
}

func (facts AttentionFacts) waitingHandoffs(now time.Time) []Attention {
	var found []Attention
	for _, handoff := range facts.Handoffs {
		if handoff.Since.IsZero() || !now.After(handoff.Since.Add(attentionHandoffWaitAfter)) {
			continue
		}
		cause := handoff.Cause
		if !cause.Valid() {
			cause = HandoffWaitNoModel
		}
		next := AttentionChangeStructure
		if cause == HandoffWaitLevelsUnread && handoff.ThreadID != 0 {
			next = AttentionOpenThread
		}
		found = append(found, Attention{
			Kind:      AttentionHandoffWaiting,
			NextStep:  next,
			Since:     handoff.Since,
			Seat:      handoff.Seat,
			ThreadID:  handoff.ThreadID,
			WaitCause: cause,
		})
	}
	return found
}

func (facts AttentionFacts) pausedSeats() []Attention {
	if facts.Crew.Mode == CrewObserves {
		return nil
	}
	var found []Attention
	for _, absence := range facts.Work.Situation.Absences {
		if absence.PauseLifted {
			continue
		}
		found = append(found, Attention{
			Kind:     AttentionCrewPaused,
			NextStep: AttentionLiftPause,
			Since:    absence.AbsentSince,
			Seat:     absence.Seat,
		})
	}
	return found
}
