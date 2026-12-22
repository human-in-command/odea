package installation

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/api"
)

func TestExplainCodeRefusal(t *testing.T) {
	refusal := func(name string) error { return enrollmentRefusal{&api.Refusal{ErrorName: name}} }
	if got := explainCodeRefusal(refusal("machine_exists"), "laptop", "retry"); got.Error() != NameTaken("laptop") {
		t.Errorf("machine_exists: %v", got)
	}
	if got := explainCodeRefusal(refusal("code_expired"), "laptop", "retry"); got.Error() != "the installation code has expired: retry" {
		t.Errorf("code_expired: %v", got)
	}
	other := errors.New("network down")
	if got := explainCodeRefusal(other, "laptop", "retry"); !errors.Is(got, other) {
		t.Errorf("other error: %v", got)
	}
	if got := explainCodeRefusal(nil, "laptop", "retry"); got != nil {
		t.Errorf("no error: %v", got)
	}
}

func TestChoicesSummary(t *testing.T) {
	body := map[string]map[string]string{
		"tools":         {"claude": "confirmed", "codex": "confirmed"},
		"roots":         {"/r": "confirmed"},
		"tool_accounts": {},
	}
	if got, want := choicesSummary(body), "2 tool(s), 1 root(s), 0 account(s)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	body["tools"]["codex"] = "excluded"
	if got := choicesSummary(body); !strings.HasPrefix(got, "1 tool(s) enabled (1 excluded), ") {
		t.Errorf("got %q", got)
	}
}

func TestRunStep(t *testing.T) {
	av := &Progress{}
	if !runStep(av, "first", func() error { return nil }) {
		t.Fatal("a step without error succeeds")
	}
	if runStep(av, "second", func() error { return errors.New("boom") }) {
		t.Fatal("a step with an error fails")
	}
	steps := av.View().Steps
	if len(steps) != 2 || steps[0].State != "fait" || steps[1].State != "echec" || steps[1].Detail != "boom" {
		t.Errorf("steps %+v", steps)
	}
}
