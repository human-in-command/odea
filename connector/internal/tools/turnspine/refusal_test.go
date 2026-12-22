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

// A refusal certain by type gives up: the batch is dropped, never retried.
func TestTurnRefusedGivesUpOnCertainMCPRefusal(t *testing.T) {
	core, events := refusalCore(t)
	certain := fmt.Errorf("pre-flight: %w", &mcpconf.GlobalRefusal{Reason: "global MCP server \"x\" is not allowed"})
	if got := TurnRefused(core, "k1", certain); got != TurnGaveUp {
		t.Fatalf("outcome = %d, want TurnGaveUp", got)
	}
	if len(*events) != 1 || !(*events)[0].GaveUp {
		t.Fatalf("events = %+v, want one gave-up event", *events)
	}
}

// Mandatory: a failure that is not a certain MCP refusal is always retried,
// whatever its text says (the classification is by type, never by message).
func TestTurnRefusedStillRetriesOtherFailures(t *testing.T) {
	for _, err := range []error{
		errors.New("headersHelper failed for MCP server(s): api (exit code 1)"),
		errors.New("global MCP server \"x\" in /f is not in allowed_global_mcps"), // same words, plain error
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
