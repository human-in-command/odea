package opencode

import "testing"

// Whatever the words of the refusal, the stop of an exhausted plan states the fact.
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
		"turn stopped: Rate limit exceeded", // a short limit, may pass by itself
		"turn stopped: upstream temporarily rate-limited",
		"turn stopped: model does not exist: some-model",
		"turn stopped: connection refused",
		silentTurnMessage,
		"Monthly limit reached",
	} {
		if stoppedOnPlan(message) {
			t.Errorf("%q carries a plan fact", message)
		}
	}
}
