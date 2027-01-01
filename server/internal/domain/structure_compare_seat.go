package domain

import (
	"reflect"
	"slices"
)

func compareSeat(before, after Seat) []fieldEffect {
	rest := after
	rest.Name, rest.Above, rest.Brief, rest.Levels, rest.HeldBy = before.Name, before.Above, before.Brief, before.Levels, before.HeldBy
	rest.ReinforceAt, rest.SessionsUnder, rest.OpensThreads = before.ReinforceAt, before.SessionsUnder, before.OpensThreads
	rest.QuestionsOwner, rest.AnswerWithin, rest.SessionsEnd = before.QuestionsOwner, before.AnswerWithin, before.SessionsEnd
	return []fieldEffect{
		{"name", widensWhen(before.Name != after.Name)},
		{string(SeatConstraintPlace), widensWhen(before.Above != after.Above)},
		{string(SeatConstraintBrief), widensWhen(before.Brief != after.Brief)},
		{string(SeatConstraintLevels), compareLevels(before.Levels, after.Levels)},
		{string(SeatConstraintHeldBy), compareLimit(before.HeldBy, after.HeldBy)},
		{string(SeatConstraintReinforcement), compareLimit(optionalLimit(after.ReinforceAt), optionalLimit(before.ReinforceAt))},
		{string(SeatConstraintSessionsUnder), compareLimit(optionalLimit(before.SessionsUnder), optionalLimit(after.SessionsUnder))},
		{string(SeatConstraintOpensThreads), compareThreadOpening(before.OpensThreads, after.OpensThreads)},
		{string(SeatConstraintQuestionsOwner), compareQuestionsOwner(before.QuestionsOwner, after.QuestionsOwner)},
		{string(SeatConstraintAnswerWithin), widensWhen(before.AnswerWithin != after.AnswerWithin)},
		{string(SeatConstraintSessionsEnd), widensWhen(before.SessionsEnd != after.SessionsEnd)},
		{structureOtherField, widensWhen(!reflect.DeepEqual(before, rest))},
	}
}

func optionalLimit(number *int) PlanCount {
	if number == nil {
		return PlanCount{Unlimited: true}
	}
	return PlanCount{AtMost: *number}
}

func compareLimit(before, after PlanCount) StructureEffect {
	switch {
	case before == after:
		return StructureEffectNone
	case before.Unlimited, !after.Unlimited && after.AtMost < before.AtMost:
		return StructureEffectTightens
	}
	return StructureEffectWidens
}

func compareLevels(before, after SeatLevels) StructureEffect {
	ordered := AllCognitiveLevels()
	rest := after
	rest.Highest = before.Highest
	switch {
	case before == after:
		return StructureEffectNone
	case before == rest && slices.Index(ordered, after.Highest) < slices.Index(ordered, before.Highest):
		return StructureEffectTightens
	}
	return StructureEffectWidens
}

func compareQuestionsOwner(before, after bool) StructureEffect {
	if before && !after {
		return StructureEffectTightens
	}
	return widensWhen(before != after)
}

func compareThreadOpening(before, after *SeatThreadOpening) StructureEffect {
	former, next := before.orUnlimited(), after.orUnlimited()
	rest := next
	rest.Total, rest.Templates, rest.OnRequestOf = former.Total, former.Templates, former.OnRequestOf
	effect := compareLimit(*former.Total, *next.Total).and(widensWhen(!reflect.DeepEqual(former, rest)))
	for _, entry := range former.Templates {
		index := slices.IndexFunc(next.Templates, func(kept SeatThreadTemplate) bool { return kept.Template == entry.Template })
		if index < 0 {
			return StructureEffectWidens
		}
		kept := next.Templates[index]
		effect = effect.and(compareLimit(optionalLimit(entry.AtMost), optionalLimit(kept.AtMost)))
		kept.AtMost = entry.AtMost
		effect = effect.and(widensWhen(kept != entry))
	}
	for _, entry := range next.Templates {
		effect = effect.and(widensWhen(!former.lists(entry.Template)))
	}
	for _, requester := range next.OnRequestOf {
		effect = effect.and(widensWhen(!slices.Contains(former.OnRequestOf, requester)))
	}
	for _, requester := range former.OnRequestOf {
		if slices.Contains(next.OnRequestOf, requester) {
			continue
		}
		if requester != SeatThreadForOutside {
			return StructureEffectWidens
		}
		effect = effect.and(StructureEffectTightens)
	}
	return effect
}

func (opening *SeatThreadOpening) orUnlimited() SeatThreadOpening {
	var complete SeatThreadOpening
	if opening != nil {
		complete = *opening
	}
	if complete.Total == nil {
		complete.Total = &PlanCount{Unlimited: true}
	}
	return complete
}
