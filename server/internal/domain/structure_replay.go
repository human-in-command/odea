package domain

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

func ReplayStructure(plan StructurePlan, mapping StructureReplayMapping, activity RecordedActivity) (StructureReplayReport, *Refusal) {
	lineages := newReplayLineages(activity)
	owner, refusal := lineages.takeSeats(mapping)
	if refusal != nil {
		return StructureReplayReport{}, refusal
	}
	threads := newReplayThreads(activity, mapping)
	if refusal := threads.checkMapped(mapping); refusal != nil {
		return StructureReplayReport{}, refusal
	}
	replay := structureReplay{
		plan: plan, owner: owner, lineages: lineages, threads: threads, ruled: threads.ruled(),
		tally: replayTally{}, gaps: map[StructureReplayGap]int{},
	}
	gestures := slices.Clone(activity.Gestures)
	slices.SortStableFunc(gestures, func(left, right RecordedGesture) int {
		return cmp.Or(left.At.Compare(right.At), compareAutomatic(left, right))
	})
	for _, gesture := range gestures {
		if !gesture.At.Before(activity.Until) {
			break
		}
		if !gesture.At.Before(activity.Since) {
			replay.judge(gesture)
		}
		threads.apply(gesture, lineages)
		lineages.apply(gesture)
	}
	report := StructureReplayReport{
		Since: activity.Since, Until: activity.Until,
		Answers: replay.tally.sorted(), NotJudged: sortedGaps(replay.gaps),
		WithoutSeat: lineages.withoutSeat(activity.Since, activity.Until),
		Responses:   lineages.responseTimes(owner, activity),
	}
	report.Unclassified, report.Liaison = threads.apart(activity.Since)
	return report, nil
}

func compareAutomatic(left, right RecordedGesture) int {
	switch {
	case left.IsAutomatic == right.IsAutomatic:
		return 0
	case right.IsAutomatic:
		return -1
	}
	return 1
}

func sortedGaps(counts map[StructureReplayGap]int) []StructureReplayGap {
	gaps := make([]StructureReplayGap, 0, len(counts))
	for gap, count := range counts {
		gap.Count = count
		gaps = append(gaps, gap)
	}
	slices.SortFunc(gaps, func(left, right StructureReplayGap) int {
		return cmp.Or(cmp.Compare(left.Gesture, right.Gesture), cmp.Compare(left.Cause, right.Cause))
	})
	return gaps
}

func (lineages replayLineages) takeSeats(mapping StructureReplayMapping) (int64, *Refusal) {
	owner := int64(0)
	for _, code := range slices.Sorted(maps.Keys(mapping.Sessions)) {
		seat := mapping.Sessions[code]
		lineage := lineages.byCode(code)
		if lineage == nil {
			return 0, mappingRefusal(fmt.Sprintf("No session has the code %q.", code))
		}
		if lineage.seat != "" && lineage.seat != seat {
			return 0, mappingRefusal(fmt.Sprintf(
				"Session %q is given seat %q, and another relay of the same session seat %q.", code, seat, lineage.seat))
		}
		account := lineages.agents[lineage.agentAt(lineage.end())].Account
		if owner != 0 && account != owner {
			return 0, mappingRefusal(fmt.Sprintf("Session %q belongs to another person than the others.", code))
		}
		owner, lineage.seat = account, seat
	}
	lineages.placeUnderSeats()
	return owner, nil
}
