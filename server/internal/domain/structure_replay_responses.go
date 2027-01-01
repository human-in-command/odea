package domain

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

func (lineages replayLineages) responseTimes(owner int64, activity RecordedActivity) []StructureReplayResponse {
	type pair struct{ asking, asked CrewMember }
	requests, delays := map[pair]int{}, map[pair][]time.Duration{}
	for _, request := range activity.Requests {
		if request.IsAutomatic || request.AskedAt.Before(activity.Since) || !request.AskedAt.Before(activity.Until) {
			continue
		}
		asking, knowsAsking := lineages.place(owner, request.By)
		asked, knowsAsked := lineages.place(owner, request.Asked)
		if !knowsAsking || !knowsAsked || (asking.Seat == "" && asked.Seat == "") {
			continue
		}
		between := pair{asking, asked}
		requests[between]++
		if request.AnsweredAt != nil && request.AnsweredAt.Before(activity.Until) {
			delays[between] = append(delays[between], request.AnsweredAt.Sub(request.AskedAt))
		}
	}
	pairs := slices.SortedFunc(maps.Keys(requests), func(left, right pair) int {
		return cmp.Or(cmp.Compare(left.asked.describe(), right.asked.describe()), cmp.Compare(left.asking.describe(), right.asking.describe()))
	})
	responses := make([]StructureReplayResponse, 0, len(pairs))
	for _, between := range pairs {
		answered := slices.Sorted(slices.Values(delays[between]))
		responses = append(responses, StructureReplayResponse{
			Asking: between.asking, Asked: between.asked, Requests: requests[between], Answered: len(answered),
			Median: percentile(answered, 50), Slow: percentile(answered, 90),
		})
	}
	return responses
}

func (lineages replayLineages) place(owner int64, actor RecordedActor) (CrewMember, bool) {
	member := lineages.member(actor)
	isPlaced := member.Party == PlanPartySeat || (member.Party == PlanPartyOwner && member.Account == owner)
	return CrewMember{Party: member.Party, Seat: member.Seat}, isPlaced
}

func percentile(sorted []time.Duration, percent int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[(len(sorted)*percent+99)/100-1]
}
