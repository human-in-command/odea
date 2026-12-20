package domain

import "time"

// ForYouHandoffFacts carries the durable and live facts needed to decide
// whether an unseen handoff surfaces a card in "For you". The caller reads
// the facts and stamps now; the domain never touches SQL, HTTP, or a clock.
type ForYouHandoffFacts struct {
	State                 string
	Seen                  bool
	AbandonedAt           *time.Time
	DoneAt                *time.Time
	SessionEnded          bool
	LaterHandoffSucceeded bool
	HasSuccessor          bool
	SuccessorEnded        bool
	// SuccessorWorked reports any durable work by the successor since DoneAt
	// (messages, requests, reactions, or recorded activity minutes).
	SuccessorWorked bool
	// SuccessorPresence carries live ephemeral presence facts when available.
	SuccessorPresence   *PresenceFacts
	SuccessorLastBusyAt *time.Time
	SuccessorPulseState string
}

// ForYouHandoffDecision is the pure verdict of EvaluateForYouHandoffCard.
type ForYouHandoffDecision struct {
	Show   bool
	Silent bool
}

// EvaluateForYouHandoffCard decides whether an unseen handoff shows an
// abandoned or silent card in "For you" at time now.
//
// An abandoned handoff shows only while the session is open and no later
// handoff of that session succeeded. A completed handoff shows as silent only
// after the return grace delay, while its successor is open and has not
// worked (durably or via live presence) since it took over.
func EvaluateForYouHandoffCard(f ForYouHandoffFacts, now time.Time) ForYouHandoffDecision {
	if f.Seen {
		return ForYouHandoffDecision{}
	}
	switch f.State {
	case HandoffStateAbandoned:
		if f.AbandonedAt == nil || f.SessionEnded || f.LaterHandoffSucceeded {
			return ForYouHandoffDecision{}
		}
		return ForYouHandoffDecision{Show: true}
	case HandoffStateDone:
		if f.DoneAt == nil || !f.HasSuccessor || f.SuccessorEnded || f.SuccessorWorked {
			return ForYouHandoffDecision{}
		}
		delay := time.Duration(HandoffDefaultReturnDelayMins * float64(time.Minute))
		if !now.UTC().After(f.DoneAt.UTC().Add(delay)) {
			return ForYouHandoffDecision{}
		}
		if successorBusySinceTakeover(f, now) {
			return ForYouHandoffDecision{}
		}
		return ForYouHandoffDecision{Show: true, Silent: true}
	default:
		return ForYouHandoffDecision{}
	}
}

func successorBusySinceTakeover(f ForYouHandoffFacts, now time.Time) bool {
	if f.SuccessorLastBusyAt != nil && !f.SuccessorLastBusyAt.Before(*f.DoneAt) {
		return true
	}
	if f.SuccessorPulseState == "alive_busy" {
		return true
	}
	if f.SuccessorPresence != nil && SessionBusy(*f.SuccessorPresence, now) {
		return true
	}
	return false
}
