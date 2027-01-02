package domain

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

const CrewFillBriefText = "You have been started to take your seat. Read your welcome sheet, your seat brief, and your seat limits. Do not look for work on your own, and do not post in any thread to announce your arrival. Wait for instructions or requests, and end this turn with Done."

var (
	ErrCrewFillNotNeeded      = errors.New("seat does not need to be filled")
	ErrCrewFillNoPlace        = errors.New("seat has no free place for crew fill")
	ErrCrewFillPaused         = errors.New("crew is paused and cannot be filled")
	ErrCrewFillWaitingRemoval = errors.New("crew is waiting to be dissolved and cannot be filled")
)

func ShouldAutoFillOnInstall(caller StructureCaller, version StructureVersion) bool {
	return caller.IsOwner || version.State() == StructureVersionValidated
}

func CheckCrewFill(isPaused, waitingRemoval bool) *Refusal {
	if waitingRemoval {
		refusal := Conflict(
			apiv3.CodeStructureRefuses,
			"This crew is waiting to be dissolved.",
			"Cancel the waiting dissolution before filling its empty seats.",
		)
		refusal.Cause = ErrCrewFillWaitingRemoval
		return refusal
	}
	if !isPaused {
		return nil
	}
	refusal := Conflict(
		apiv3.CodeStructureRefuses,
		"This crew is paused.",
		"Resume the crew before filling its empty seats.",
	)
	refusal.Cause = ErrCrewFillPaused
	return refusal
}

func (plan StructurePlan) SeatsTopDown() []Seat {
	ordered := slices.Clone(plan.Seats)
	depths := make(map[SeatKey]int, len(ordered))
	for _, seat := range ordered {
		depths[seat.Key] = len(plan.seatsAbove(seat.Key))
	}
	slices.SortStableFunc(ordered, func(left, right Seat) int {
		return cmp.Compare(depths[left.Key], depths[right.Key])
	})
	return ordered
}

func (levels SeatLevels) PreferredAutoLevel() CognitiveLevel {
	capped, ok := levels.WithoutMax()
	if !ok {
		return ""
	}
	base := cmp.Or(capped.Lowest, CognitiveLevelStandard)
	return capped.Within(base)
}

func (work CrewWork) CheckFillSeat(seat SeatKey) error {
	if work.IsRemoved {
		return ErrCrewFillNotNeeded
	}
	if work.WaitingRemoval {
		return ErrCrewFillWaitingRemoval
	}
	if work.Situation.IsPaused() {
		return ErrCrewFillPaused
	}
	planned, ok := work.Situation.Plan.SeatOf(seat)
	if !ok {
		return ErrCrewFillNotNeeded
	}
	if work.Situation.heldBy(seat) > 0 {
		return ErrCrewFillNotNeeded
	}
	if !work.Situation.HasFreePlace(seat, "") {
		return ErrCrewFillNoPlace
	}
	if _, canAuto := planned.Levels.WithoutMax(); !canAuto {
		return ErrOutsideLevels
	}
	return nil
}

func (work CrewWork) EmptySeatsTopDown() []Seat {
	var empty []Seat
	for _, seat := range work.Situation.Plan.SeatsTopDown() {
		if work.Situation.heldBy(seat.Key) == 0 {
			empty = append(empty, seat)
		}
	}
	return empty
}

func CrewFillOrigin(work CrewWork, seat SeatKey) StructureOrigin {
	return StructureOrigin{
		CrewID:      work.CrewID,
		StructureID: work.StructureID,
		Version:     work.Version,
		Kind:        StructureObjectSeat,
		Key:         string(seat),
		Constraint:  string(SeatConstraintHeldBy),
	}
}

func CrewFillRole(seat Seat) string {
	return OneLine(cmp.Or(strings.TrimSpace(seat.Name), string(seat.Key)), 60)
}

func ClassifyCrewFillError(err error) CrewFillReason {
	if errors.Is(err, ErrCrewFillNoPlace) || errors.Is(err, ErrReinforcementNoPlace) {
		return CrewFillNoPlace
	}
	if errors.Is(err, ErrOutsideLevels) {
		return CrewFillNoAgent
	}
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		return CrewFillLaunchFailed
	}
	switch refusal.Code {
	case apiv3.CodeNoMachine, apiv3.CodeMachineRequired, apiv3.CodeMachineRetired,
		apiv3.CodeMachineAway, apiv3.CodeInvalidMachine,
		apiv3.CodeRepositoryNotApproved, apiv3.CodeRepositoryNeedsApproval,
		apiv3.CodeRepositoryExcluded, apiv3.CodeRepositoryNotAllowed,
		apiv3.CodeRepositoryOutsideRoots:
		return CrewFillNoMachine
	case apiv3.CodeNoUsableModel, apiv3.CodeAccountExhausted,
		apiv3.CodeAccountCredentialUnavailable, apiv3.CodeExplicitAccountRequired,
		apiv3.CodeExplicitAccountModelRequired, apiv3.CodeAccountEnded,
		apiv3.CodeToolNotDetected, apiv3.CodeToolAccountRequired, apiv3.CodeToolNotFree,
		apiv3.CodeToolToConfirm, apiv3.CodeToolExcluded, apiv3.CodeToolRemoved,
		apiv3.CodeToolConsentRequired, apiv3.CodeUntestedMajorVersion,
		apiv3.CodeLevelRequired, apiv3.CodeNoChainCandidate, CodeClientZDRRequired:
		return CrewFillNoAgent
	case apiv3.CodeInvalidField:
		for _, problem := range refusal.Fields {
			switch problem.Name {
			case "repo":
				return CrewFillNoMachine
			case "tool":
				return CrewFillNoAgent
			}
		}
		return CrewFillLaunchFailed
	default:
		return CrewFillLaunchFailed
	}
}

func PickCrewFillReason(current, next CrewFillReason) CrewFillReason {
	if current == "" {
		return next
	}
	if crewFillReasonRank(next) > crewFillReasonRank(current) {
		return next
	}
	return current
}

func crewFillReasonRank(reason CrewFillReason) int {
	switch reason {
	case CrewFillNoPlace:
		return 6
	case CrewFillLevelMax:
		return 5
	case CrewFillNoProject:
		return 4
	case CrewFillNoAgent:
		return 3
	case CrewFillLaunchFailed:
		return 2
	case CrewFillNoMachine:
		return 1
	default:
		return 0
	}
}
