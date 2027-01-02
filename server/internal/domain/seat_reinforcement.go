package domain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var (
	ErrReinforcementNotNeeded = errors.New("seat reinforcement is no longer needed")
	ErrReinforcementNoPlace   = errors.New("seat has no free place for reinforcement")
)

type SeatReinforcement struct {
	Seat           Seat
	Step           ReinforcementStep
	Reason         ReinforcementReason
	CallingRequest AwaitedRequest
	PeakRequestID  int64
	OpenCount      int
	Holders        int
	AboveSeats     []SeatKey
}

func (levels SeatLevels) WithoutMax() (SeatLevels, bool) {
	if levels.Lowest == CognitiveLevelMax {
		return SeatLevels{}, false
	}
	capped := levels
	if capped.Highest == "" || capped.Highest == CognitiveLevelMax {
		capped.Highest = CognitiveLevelExpert
	}
	return capped, true
}

func (work CrewWork) SeatReinforcements(awaited []AwaitedRequest, claimed map[int64]bool) []SeatReinforcement {
	if work.IsRemoved || !work.IsValidated || work.Situation.IsPaused() {
		return nil
	}
	if work.Mode != CrewBlocks && work.Mode != CrewObserves {
		return nil
	}
	var decisions []SeatReinforcement
	for _, seat := range work.Situation.Plan.Seats {
		if seat.ReinforceAt == nil || *seat.ReinforceAt < 1 || !seat.HeldBy.AllowsSeveral() {
			continue
		}
		decisions = append(decisions, work.seatReinforcementFor(seat, awaited, claimed))
	}
	return decisions
}

func (work CrewWork) seatReinforcementFor(seat Seat, awaited []AwaitedRequest, claimed map[int64]bool) SeatReinforcement {
	arrived := work.Situation.arrivedIn(seat.Key)
	total := work.Situation.heldBy(seat.Key)
	requests := seatOpenRequests(work.CrewID, seat.Key, awaited)
	decision := SeatReinforcement{
		Seat:          seat,
		Step:          ReinforcementStepNothing,
		PeakRequestID: maxRequestMessageID(requests),
		OpenCount:     len(requests),
		Holders:       total,
		AboveSeats:    work.Situation.Plan.seatsAbove(seat.Key),
	}
	bearable := *seat.ReinforceAt * total
	if arrived == 0 || len(requests) <= bearable {
		return decision
	}
	if !work.Situation.HasFreePlace(seat.Key, "") {
		return decision.withBlockAlert(work.Mode, ReinforcementNoPlace)
	}
	if _, canAuto := seat.Levels.WithoutMax(); !canAuto {
		return decision.withBlockAlert(work.Mode, ReinforcementNoAgent)
	}
	calling, found := pickCallingRequest(requests, bearable, claimed)
	if !found {
		return decision
	}
	decision.CallingRequest = calling
	if work.Mode == CrewObserves {
		decision.Step = ReinforcementStepObserve
	} else {
		decision.Step = ReinforcementStepLaunch
	}
	return decision
}

func (reinforcement SeatReinforcement) withBlockAlert(mode CrewMode, reason ReinforcementReason) SeatReinforcement {
	if mode == CrewBlocks {
		reinforcement.Step = ReinforcementStepTellAbove
		reinforcement.Reason = reason
	}
	return reinforcement
}

func (work CrewWork) AboveLineages(seat SeatKey) []int64 {
	for _, above := range work.Situation.Plan.seatsAbove(seat) {
		var awake []int64
		var present []int64
		for _, session := range work.Situation.Sessions {
			if session.Seat != above || session.Lineage == 0 {
				continue
			}
			present = append(present, session.Lineage)
			if session.CanAnswer {
				awake = append(awake, session.Lineage)
			}
		}
		if len(awake) > 0 {
			return awake
		}
		if len(present) > 0 {
			return present
		}
	}
	return nil
}

func seatOpenRequests(crewID int64, seat SeatKey, awaited []AwaitedRequest) []AwaitedRequest {
	var matched []AwaitedRequest
	for _, request := range awaited {
		if request.IsStopping || request.IsHolderGone || request.HolderPause.IsWaiting {
			continue
		}
		if request.Holder.memberOf(crewID).Seat != seat {
			continue
		}
		matched = append(matched, request)
	}
	slices.SortFunc(matched, func(left, right AwaitedRequest) int {
		return cmp.Or(
			left.Request.PostedAt.Compare(right.Request.PostedAt),
			cmp.Compare(left.Request.MessageID, right.Request.MessageID),
			cmp.Compare(left.StatusID, right.StatusID),
		)
	})
	seen := make(map[int64]bool, len(matched))
	unique := make([]AwaitedRequest, 0, len(matched))
	for _, request := range matched {
		if seen[request.Request.MessageID] {
			continue
		}
		seen[request.Request.MessageID] = true
		unique = append(unique, request)
	}
	return unique
}

func maxRequestMessageID(requests []AwaitedRequest) int64 {
	var peak int64
	for _, request := range requests {
		if request.Request.MessageID > peak {
			peak = request.Request.MessageID
		}
	}
	return peak
}

func pickCallingRequest(requests []AwaitedRequest, bearable int, claimed map[int64]bool) (AwaitedRequest, bool) {
	for index := bearable; index < len(requests); index++ {
		if !claimed[requests[index].Request.MessageID] {
			return requests[index], true
		}
	}
	for index := 0; index < bearable && index < len(requests); index++ {
		if !claimed[requests[index].Request.MessageID] {
			return requests[index], true
		}
	}
	return AwaitedRequest{}, false
}

func (reinforcement SeatReinforcement) Origin(work CrewWork) StructureOrigin {
	return StructureOrigin{
		CrewID:      work.CrewID,
		StructureID: work.StructureID,
		Version:     work.Version,
		Kind:        StructureObjectSeat,
		Key:         string(reinforcement.Seat.Key),
		Constraint:  string(SeatConstraintReinforcement),
	}
}

func (reinforcement SeatReinforcement) Observation(work CrewWork, now time.Time) StructureObservation {
	return StructureObservation{
		CrewID:      work.CrewID,
		StructureID: work.StructureID,
		Version:     work.Version,
		Gesture:     StructureGestureLaunchSession,
		Verdict:     StructureVerdictYes,
		Reason:      StructureReasonForeseen,
		Ground:      StructureGround{Seat: SeatConstraintReinforcement},
		AuthorParty: PlanPartySeat,
		AuthorSeat:  reinforcement.Seat.Key,
		ThreadID:    reinforcement.CallingRequest.Request.ThreadID,
		At:          now,
	}
}

func (reinforcement SeatReinforcement) PreferredLevel() CognitiveLevel {
	capped, ok := reinforcement.Seat.Levels.WithoutMax()
	if !ok {
		return ""
	}
	base := cmp.Or(capped.Lowest, CognitiveLevelStandard)
	return capped.Within(base)
}

func (reinforcement SeatReinforcement) LaunchRole() string {
	return OneLine(cmp.Or(strings.TrimSpace(reinforcement.Seat.Name), string(reinforcement.Seat.Key)), 60)
}

func (reinforcement SeatReinforcement) BriefLine() string {
	label := cmp.Or(strings.TrimSpace(reinforcement.Seat.Name), string(reinforcement.Seat.Key))
	return fmt.Sprintf("Reinforcement for seat %q: handle request #%d in thread %d.",
		label, reinforcement.CallingRequest.Request.MessageID, reinforcement.CallingRequest.Request.ThreadID)
}

func (reinforcement SeatReinforcement) AlertLine(reason ReinforcementReason) string {
	label := cmp.Or(strings.TrimSpace(reinforcement.Seat.Name), string(reinforcement.Seat.Key))
	switch reason {
	case ReinforcementNoAgent:
		return OneLine(fmt.Sprintf("Seat %q has %d open requests for %d holder(s) and cannot be reinforced: no agent of its level is available.",
			label, reinforcement.OpenCount, reinforcement.Holders), 200)
	default:
		return OneLine(fmt.Sprintf("Seat %q has %d open requests for %d holder(s) and cannot be reinforced: no free place in the structure.",
			label, reinforcement.OpenCount, reinforcement.Holders), 200)
	}
}

func ReinforcementHandedLine(session string, messageID, threadID int64) string {
	return OneLine(fmt.Sprintf("Request #%d in thread %d was handed to reinforcement session %s.", messageID, threadID, session), 200)
}

func ReinforcementReceivedLine(seatName string, messageID, threadID int64) string {
	return OneLine(fmt.Sprintf("Reinforcement for seat %q: request #%d in thread %d was handed to you.", seatName, messageID, threadID), 200)
}
