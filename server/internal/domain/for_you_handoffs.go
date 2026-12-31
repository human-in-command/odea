package domain

import "time"

// The caller reads the facts and stamps now; the domain never touches SQL, HTTP, or a clock.
type ForYouHandoffFacts struct {
	State                 string
	Seen                  bool
	AbandonedAt           *time.Time
	DoneAt                *time.Time
	SessionEnded          bool
	LaterHandoffSucceeded bool
	HasSuccessor          bool
	SuccessorEnded        bool
	SuccessorWorked       bool
	SuccessorPresence     *PresenceFacts
	SuccessorLastBusyAt   *time.Time
	SuccessorPulseState   string
}

type ForYouHandoffDecision struct {
	Show   bool
	Silent bool
}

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
