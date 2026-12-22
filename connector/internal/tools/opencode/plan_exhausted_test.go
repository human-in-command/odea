package opencode

import "testing"

// The stop of an exhausted plan states the fact, whatever the words of the
// refusal: the five sentences of the ticket are all read as a plan stop.
func TestExhaustedPlanStopStatesTheFact(t *testing.T) {
	for _, sentence := range []string{
		"Key limit exceeded",
		"Monthly limit reached",
		"Spending limit reached",
		"Insufficient credit",
		"Rate limit exceeded: 50 requests per day",
	} {
		r := ParseOutput(stopEvent(sentence))
		if !stoppedOnPlan(r.ErrMessage) {
			t.Errorf("stop of %q carries no plan fact (message %q)", sentence, r.ErrMessage)
		}
	}
}

// What is not a plan stop keeps its report exactly as before.
func TestNoPlanFactOutsideAPlanStop(t *testing.T) {
	for _, message := range []string{
		"turn stopped: Rate limit exceeded",               // a short limit, may pass by itself
		"turn stopped: upstream temporarily rate-limited", // a busy model
		"turn stopped: model does not exist: some-model",  // a withdrawn model
		"turn stopped: connection refused",                // a network error
		silentTurnMessage,                                 // the silent watch: stalled, not refused
		"Monthly limit reached",                           // no stop prefix: not a stop of the adapter
	} {
		if stoppedOnPlan(message) {
			t.Errorf("%q carries a plan fact", message)
		}
	}
}
