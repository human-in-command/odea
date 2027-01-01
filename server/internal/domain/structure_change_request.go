package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

type StructureChangeRequest struct {
	Gesture           CrewChangeGesture
	Version           StructureVersion
	Mode              CrewMode
	Effect            StructureEffect
	IsRepositoryTaken bool
	IsHeldBack        bool
	HasClosedDocument bool
}

func (caller StructureCaller) AskChange(request StructureChangeRequest) StructureAnswer {
	if caller.IsOwner {
		return allowGesture(StructureReasonForeseen)
	}
	switch request.Gesture {
	case CrewChangeInstall:
		return caller.askInstall(request)
	case CrewChangeEditDraft:
		return caller.askEditDraft(request)
	case CrewChangeValidate:
		return askOwner("Only the owner of a structure validates one of its versions.")
	case CrewChangeReplace:
		return askOwner("Only the owner gives a crew another structure.")
	case CrewChangeRemove:
		return askOwner("Only the owner removes a crew.")
	case CrewChangeSwitchMode:
		return askOwner("Only the owner switches a crew between observe and block.")
	case CrewChangeArchive:
		return askOwner("Only the owner archives a structure.")
	case CrewChangeRestore:
		return askOwner("Only the owner restores a structure.")
	}
	return askOwner("This change belongs to the owner.")
}

func (caller StructureCaller) askInstall(request StructureChangeRequest) StructureAnswer {
	isDraft := request.Version.State() == StructureVersionDraft
	switch {
	case caller.CrewID != 0:
		return askOwner("You work in a crew: an agent sets one up alone only when it holds no seat.")
	case request.IsRepositoryTaken:
		return askOwner("This repository already has a crew: an agent sets up only the first one alone.")
	case isDraft && request.IsHeldBack:
		return askOwner("The owner was asked to validate this version, and has not accepted it.")
	case isDraft && !caller.isOneOf(request.Version.AuthorSessionID):
		return askOwner("This version is a draft written by someone else, and nobody validated it.")
	case isDraft && request.HasClosedDocument:
		return askOwner("This draft pins a document that you cannot read, and nobody validated it.")
	case request.Mode != CrewObserves:
		return refuseGesture(StructureReasonForbidden, StructureGround{}, "A crew set up by an agent starts in observe.",
			"Install it in observe. The owner may then switch it to block.")
	case isDraft:
		return CheckDraftWithoutOwner(request.Version.Plan)
	}
	return allowGesture(StructureReasonForeseen)
}

func (caller StructureCaller) askEditDraft(request StructureChangeRequest) StructureAnswer {
	switch {
	case !caller.isOneOf(request.Version.AuthorSessionID):
		return askOwner("A crew follows this draft, and its last version was written by someone else.")
	case request.Effect == StructureEffectWidens:
		return askOwner("A crew follows this draft, and this change does more than tighten it.")
	}
	return allowGesture(StructureReasonForeseen)
}

func (caller StructureCaller) AskOverWaiting(waiting WaitingCrewChange, version StructureVersion, next StructureSnapshot) StructureAnswer {
	switch {
	case caller.IsOwner:
		return allowGesture(StructureReasonForeseen)
	case !caller.isOneOf(waiting.DecidedBy):
		return askOwner("A change decided by the owner or by another agent still waits in a crew, and this one would replace it.")
	}
	return caller.askEditDraft(StructureChangeRequest{Version: version, Effect: CompareStructures(version.Snapshot(), next).Effect})
}

func CheckDraftWithoutOwner(plan StructurePlan) StructureAnswer {
	const propose = "Propose the structure to the owner, who may validate it."
	if ground, where := plan.opensOutside(); where != "" {
		return refuseGesture(StructureReasonOutside, ground,
			fmt.Sprintf("You cannot put this draft to work yourself: it opens the outside (%s).", where), propose)
	}
	for _, seat := range plan.Seats {
		if seat.Levels.Highest == CognitiveLevelMax {
			return refuseGesture(StructureReasonForbidden, onSeat(SeatConstraintLevels),
				fmt.Sprintf("You cannot put this draft to work yourself: the seat %q allows the level max.", seat.Name), propose)
		}
	}
	return allowGesture(StructureReasonForeseen)
}

func (plan StructurePlan) opensOutside() (StructureGround, string) {
	for _, list := range [][]PlanThread{plan.Threads, plan.Templates} {
		for _, thread := range list {
			if thread.hasParty(PlanPartyOutside) {
				return onThread(PlanThreadConstraintParticipants), fmt.Sprintf("thread %q", thread.Name)
			}
		}
	}
	for _, seat := range plan.Seats {
		if seat.OpensThreads.opensFor(PlanPartyOutside) {
			return onSeat(SeatConstraintOpensThreads), fmt.Sprintf("seat %q", seat.Name)
		}
	}
	return StructureGround{}, ""
}

func askOwner(why string) StructureAnswer {
	return StructureAnswer{
		Verdict: StructureVerdictAgreement, Reason: StructureReasonNotForeseen, Approver: CrewMember{Party: PlanPartyOwner},
		Why: why, WhatToDo: "Tell the owner what should change, and why.",
	}
}

func (answer StructureAnswer) ChangeRefusal() *Refusal {
	if answer.Verdict == StructureVerdictYes {
		return nil
	}
	return Forbidden(apiv3.CodeNotOwner, answer.Why, answer.WhatToDo)
}
