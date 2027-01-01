package domain

import "fmt"

func (followup AgreementFollowup) why() string {
	if followup.From.Key == "" {
		return RequestUnansweredSeatLeft.why()
	}
	if len(followup.Former) == 0 {
		return fmt.Sprintf("no session of the seat %q is awake to answer", followup.From.Name)
	}
	return fmt.Sprintf("the seat %q was reminded and has not answered", followup.From.Name)
}

func (followup AgreementFollowup) LineToApprover(ask string) string {
	switch followup.Step {
	case SeatWaitRemind:
		return "Odea: this still waits for your answer. " + ask
	case SeatWaitMoveUp:
		return fmt.Sprintf("Odea: this is now yours to answer: %s. ", followup.why()) + ask
	case SeatWaitNothing:
	}
	return ask
}

func (followup AgreementFollowup) LineToAsker() string {
	return fmt.Sprintf("Odea: agreement %d now waits for %s: %s. Do not do it again: Odea does it once it is agreed, and tells you the answer.",
		followup.Wait.Agreement.ID, followup.Approver.describe(), followup.why())
}

func (followup AgreementFollowup) LineToFormer() string {
	return fmt.Sprintf("Odea: agreement %d went from your seat to %s: you no longer have to answer it.", followup.Wait.Agreement.ID, followup.Approver.describe())
}
