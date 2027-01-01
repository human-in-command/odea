package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type AgreementAnswer struct {
	IsAccepted bool
	Reason     string
}

func (answer AgreementAnswer) Check() *Refusal {
	if !answer.IsAccepted && strings.TrimSpace(answer.Reason) == "" {
		return InvalidInput(apiv3.CodeInvalidField, "A refusal needs a reason.", "Say why: odea agreement <n> no --reason \"...\".")
	}
	return nil
}

func (work CrewWork) CheckAgreementAnswer(agreement CrewAgreement, actor Actor, lineage int64) *Refusal {
	isOwner := actor.Kind == ActorOperator && actor.UserID == agreement.OwnerUserID
	isOfSeat := actor.Kind == ActorSession && slices.Contains(work.Situation.ableToAgree(agreement.Approver.Seat, agreement.Asker), lineage)
	if !isOwner && !isOfSeat {
		return Forbidden(apiv3.CodeAccessDenied, fmt.Sprintf("Agreement %d is not yours to answer: it waits for %s.", agreement.ID, agreement.Approver.describe()),
			"Leave it to them: neither the one who asks, nor its seat, nor a session it launched can answer.")
	}
	if agreement.State != CrewAgreementPending {
		return Conflict(apiv3.CodeAlreadyDecided, fmt.Sprintf("Agreement %d is already answered.", agreement.ID), "There is nothing more to do.")
	}
	return nil
}
