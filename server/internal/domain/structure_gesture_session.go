package domain

import (
	"fmt"
	"slices"
	"strings"
)

func judgeLaunchSession(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	requester, launched := gesture.By, gesture.Target.Seat
	base := situation.baseSeat(requester)
	switch {
	case requester.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onSeat(SeatConstraintPlace), "Someone from outside cannot launch a session.")
	case situation.isHelper(requester):
		return situation.refuseFixed(requester, onSeat(SeatConstraintPlace), "A session without a seat launches no other.")
	case launched == "" && base == "":
		return allowGesture(StructureReasonNotConcerned)
	case launched == "":
		if refusal, reached := situation.sessionsUnderLimit(requester, append([]SeatKey{base}, situation.Plan.seatsAbove(base)...)); reached {
			return refusal
		}
		if !(gesture.Level == "" && gesture.DeferUnknownLevel) {
			if own := firstKnownLevel(situation.session(requester.Lineage).Level); !isLevelWithin(gesture.Level, SeatLevels{Highest: own}) {
				return refuseGesture(StructureReasonLimitReached, onSeat(SeatConstraintLevels),
					"A session without a seat has at most the level of the session that launches it.",
					fmt.Sprintf("Launch it at level %q at most, or tell %s.", own, situation.tellAbove(requester).describe()))
			}
		}
		return situation.needAgreement(requester, onSeat(SeatConstraintPlace), agreementScope{}, "The plan foresees no seat for this session.")
	}
	seat, known := situation.Plan.seat(launched)
	if !known {
		return situation.refuseFixed(requester, onSeat(SeatConstraintPlace), fmt.Sprintf("The plan has no seat %q.", launched))
	}
	if held := situation.heldBy(launched); !seat.HeldBy.Unlimited && held >= seat.HeldBy.AtMost {
		return situation.refuseLimit(requester, onSeat(SeatConstraintHeldBy), fmt.Sprintf("Seat %q is held by %d of %d.", launched, held, seat.HeldBy.AtMost))
	}
	if refusal, reached := situation.sessionsUnderLimit(requester, situation.Plan.seatsAbove(launched)); reached {
		return refusal
	}
	if !(gesture.Level == "" && gesture.DeferUnknownLevel) && !isLevelWithin(gesture.Level, seat.Levels) {
		return situation.refuseLevel(requester, launched, seat.Levels)
	}
	if isSeatMember(requester) && (base == seat.Above || base == launched) {
		return allowGesture(StructureReasonForeseen)
	}
	return situation.needAgreement(requester, onSeat(SeatConstraintPlace), agreementScope{strictlyAbove: []SeatKey{launched}},
		fmt.Sprintf("The plan does not foresee that %s launches a session in seat %q.", requester.describe(), launched))
}

func (situation CrewSituation) sessionsUnderLimit(requester CrewMember, seats []SeatKey) (StructureAnswer, bool) {
	for _, key := range seats {
		seat, _ := situation.Plan.seat(key)
		if seat.SessionsUnder == nil {
			continue
		}
		if *seat.SessionsUnder == 0 {
			return situation.refuseLimit(requester, onSeat(SeatConstraintSessionsUnder), fmt.Sprintf("No session is ever launched under seat %q.", key)), true
		}
		if under := situation.sessionsUnder(key); under >= *seat.SessionsUnder {
			return situation.refuseLimit(requester, onSeat(SeatConstraintSessionsUnder),
				fmt.Sprintf("There are %d sessions under seat %q, for %d at most.", under, key, *seat.SessionsUnder)), true
		}
	}
	return StructureAnswer{}, false
}

func isLevelWithin(level CognitiveLevel, levels SeatLevels) bool {
	ordered := AllCognitiveLevels()
	rank := slices.Index(ordered, level)
	return rank >= 0 && rank >= slices.Index(ordered, levels.Lowest) && rank <= slices.Index(ordered, levels.Highest)
}

func firstKnownLevel(levels ...CognitiveLevel) CognitiveLevel {
	for _, level := range levels {
		if slices.Contains(AllCognitiveLevels(), level) {
			return level
		}
	}
	return AllCognitiveLevels()[0]
}

func (situation CrewSituation) refuseLevel(requester CrewMember, seat SeatKey, levels SeatLevels) StructureAnswer {
	allowed := fmt.Sprintf("%q at most", levels.Highest)
	if levels.Lowest != "" {
		allowed = fmt.Sprintf("between %q and %q", levels.Lowest, levels.Highest)
	}
	return refuseGesture(StructureReasonLimitReached, onSeat(SeatConstraintLevels),
		fmt.Sprintf("The level of %s is %s. An unknown level never fits.", CrewMember{Party: PlanPartySeat, Seat: seat}.describe(), allowed),
		"Choose a level within it. Otherwise: "+situation.changeOrTellAbove(requester))
}

func judgeChangeLevel(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	requester, changed := gesture.By, gesture.subject()
	base := situation.baseSeat(changed)
	isSelf := changed.isSame(requester)
	switch {
	case requester.Party == PlanPartyOutside && !isSelf:
		return situation.refuseOutside(gesture.By, onSeat(SeatConstraintLevels), "Someone from outside cannot change a level.")
	case base == "":
		return allowGesture(StructureReasonNotConcerned)
	case isSeatMember(changed):
		seat, _ := situation.Plan.seat(base)
		if !isLevelWithin(gesture.Level, seat.Levels) {
			refusal := situation.refuseLevel(requester, base, seat.Levels)
			if current := situation.session(changed.Lineage).Level; isLevelWithin(current, seat.Levels) {
				refusal.WhatToDo = fmt.Sprintf("Keep level %q, or choose", current) + strings.TrimPrefix(refusal.WhatToDo, "Choose")
			}
			return refusal
		}
	default:
		helper := situation.session(changed.Lineage)
		if ceiling := firstKnownLevel(helper.Ceiling, helper.Level); !isLevelWithin(gesture.Level, SeatLevels{Highest: ceiling}) {
			return refuseGesture(StructureReasonLimitReached, onSeat(SeatConstraintLevels),
				"A session without a seat has at most the level of the session that launched it.",
				fmt.Sprintf("Choose level %q at most.", ceiling))
		}
	}
	if isSelf || (isSeatMember(requester) && situation.Plan.isAbove(requester.Seat, base)) {
		return allowGesture(StructureReasonForeseen)
	}
	return situation.needAgreement(requester, onSeat(SeatConstraintPlace), agreementScope{strictlyAbove: []SeatKey{base}},
		fmt.Sprintf("The plan does not foresee that %s changes the level of %s.", requester.describe(), changed.describe()))
}
