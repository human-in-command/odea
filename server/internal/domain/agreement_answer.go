package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const maxAgreementReason = 500

type AgreementAnswer struct {
	IsAccepted bool
	Reason     string
}

func ReadAgreementAnswer(said, reason string) (AgreementAnswer, *Refusal) {
	if said != "yes" && said != "no" {
		return AgreementAnswer{}, InvalidInput(apiv3.CodeInvalidField, "The answer is yes or no.", "Send yes or no: nothing was decided.")
	}
	if utf8.RuneCountInString(reason) > maxAgreementReason {
		return AgreementAnswer{}, InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("The reason is longer than %d characters.", maxAgreementReason), "Shorten it: nothing was decided.")
	}
	return AgreementAnswer{IsAccepted: said == "yes", Reason: reason}, nil
}

func (answer AgreementAnswer) Check() *Refusal {
	if !answer.IsAccepted && strings.TrimSpace(answer.Reason) == "" {
		return InvalidInput(apiv3.CodeInvalidField, "A refusal needs a reason.", "Say why: odea agreement <n> no --reason \"...\".")
	}
	return nil
}

func (work CrewWork) ApproverOf(agreement CrewAgreement) CrewMember {
	if agreement.Approver.Party != PlanPartySeat {
		return agreement.Approver
	}
	asked := agreement.Approver.Seat
	for _, seat := range append([]SeatKey{asked}, work.Situation.Plan.seatsAbove(asked)...) {
		if work.Situation.canAgree(seat, agreement.Asker) {
			return CrewMember{Party: PlanPartySeat, Seat: seat}
		}
	}
	return CrewMember{Party: PlanPartyOwner}
}

func (work CrewWork) CheckAgreementAnswer(agreement CrewAgreement, actor Actor, lineage int64) *Refusal {
	isOwner := actor.Kind == ActorOperator && actor.UserID == agreement.OwnerUserID
	approver := work.ApproverOf(agreement)
	isOfSeat := actor.Kind == ActorSession && slices.Contains(work.Situation.ableToAgree(approver.Seat, agreement.Asker), lineage)
	if !isOwner && !isOfSeat {
		return Forbidden(apiv3.CodeAccessDenied, fmt.Sprintf("Agreement %d is not yours to answer: it waits for %s.", agreement.ID, approver.describe()),
			"Leave it to them: neither the one who asks, nor its seat, nor a session it launched can answer.")
	}
	if agreement.State != CrewAgreementPending {
		return Conflict(apiv3.CodeAlreadyDecided, fmt.Sprintf("Agreement %d is already answered.", agreement.ID), "There is nothing more to do.")
	}
	return nil
}
