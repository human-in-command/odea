package turnspine

import (
	"errors"
	"fmt"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
)

func refusalCore(t *testing.T) (*Core[*recConv], *[]contract.TurnResult) {
	t.Helper()
	built := NewCore[*recConv]("toolx", nil, nil, nil)
	core := &built
	var events []contract.TurnResult
	core.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	return core, &events
}

// A global MCP refusal is held like any other: the batch is never dropped.
func TestTurnRefusedKeepsTheBatchOnMCPRefusal(t *testing.T) {
	core, events := refusalCore(t)
	refusal := fmt.Errorf("pre-flight: %w", &mcpconf.GlobalRefusal{Reason: "global MCP server \"x\" is not allowed"})
	if got := TurnRefused(core, "k1", refusal); got != TurnFailed {
		t.Fatalf("outcome = %d, want TurnFailed (retried)", got)
	}
	if len(*events) != 1 || (*events)[0].GaveUp || (*events)[0].Cause != refusal.Error() {
		t.Fatalf("events = %+v, want one failed event with the reason", *events)
	}
}

// Every other pre-flight failure is retried too.
func TestTurnRefusedStillRetriesOtherFailures(t *testing.T) {
	for _, err := range []error{
		errors.New("headersHelper failed for MCP server(s): api (exit code 1)"),
		contract.NewRefusal("some other guard rail"),
		fmt.Errorf("wrapped: %w", errors.New("timeout")),
	} {
		core, events := refusalCore(t)
		if got := TurnRefused(core, "k2", err); got != TurnFailed {
			t.Fatalf("%v: outcome = %d, want TurnFailed (retried)", err, got)
		}
		if len(*events) != 1 || (*events)[0].GaveUp {
			t.Fatalf("%v: events = %+v, want one failed event, not given up", err, *events)
		}
	}
}
