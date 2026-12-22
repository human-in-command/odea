package operations

// agora relais <session> [--modele <id>] [--effort <niveau>] — the options
// read by the grammar, the body sent (same fields as odea lancer: `modele`,
// `raisonnement`), nothing without them.

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestHandoffModelEffort(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, err := g.Parse([]string{"handoff", "2643", "--outil", "gemini", "--modele", "gemini-4-carbon-high", "--effort", "high"})
	if err != nil {
		t.Fatal(err)
	}
	c := HandoffBody(A(r.Args))
	if c == nil || c.Tool != "gemini" || c.Model == nil || *c.Model != "gemini-4-carbon-high" || c.Reasoning != "high" {
		t.Fatalf("corps : %+v", c)
	}
	r, _ = g.Parse([]string{"handoff", "2643", "--outil", "gemini"})
	if c := HandoffBody(A(r.Args)); c == nil || c.Tool != "gemini" || c.Model != nil || c.Reasoning != nil {
		t.Fatalf("--outil seul : %+v", c)
	}
	r, _ = g.Parse([]string{"handoff", "2643", "--effort", "low"})
	if c := HandoffBody(A(r.Args)); c == nil || c.Model != nil || c.Reasoning != "low" {
		t.Fatalf("--effort seul : %+v", c)
	}
	r, _ = g.Parse([]string{"handoff", "2643", "--modele", ""})
	if c := HandoffBody(A(r.Args)); c == nil || c.Model == nil || *c.Model != "" || c.Reasoning != nil {
		t.Fatalf("--modele \"\" : %+v", c)
	}
	r, _ = g.Parse([]string{"handoff", "2643"})
	if c := HandoffBody(A(r.Args)); c != nil {
		t.Fatalf("sans option, un corps : %+v", c)
	}
}

func TestHandoffReasonOption(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, err := g.Parse([]string{"handoff", "2643", "--reason", "context full"})
	if err != nil {
		t.Fatal(err)
	}
	if c := HandoffBody(A(r.Args)); c == nil || c.Reason != "context full" {
		t.Fatalf("body for --reason: %+v", c)
	}
}

func TestHandoffSendsBody(t *testing.T) {
	g, seenSet := responses(v3fake.JSON(apiv3.HandoffRequestResponse{Handoff: apiv3.Handoff{ID: 5}, Line: "x"}))
	if _, err := g.handoff(A{"session": grammar.Str("2643"), "effort": grammar.Str("max")}, nil); err != nil {
		t.Fatal(err)
	}
	if v := (*seenSet)[0]; v.method != "POST" || v.path != "/api/v3/sessions/2643/handoffs" {
		t.Fatalf("appel : %+v", v)
	}
	if c := sentBody(t, seenSet); c.Get("reasoning") != "max" || c.Has("model") {
		t.Fatalf("corps : %+v", c)
	}
}

func TestHandoffHelpSaysModelAndEffort(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	c := g.Command("handoff")
	if c == nil {
		t.Fatal("no command handoff in the grammar")
	}
	help, err := g.Help("handoff")
	if err != nil {
		t.Fatal(err)
	}
	// The options are shown under their English flag, whatever the wording.
	for _, name := range []string{"tool", "model", "effort", "level"} {
		flag := ""
		for _, o := range c.Opts {
			if o.Name == name {
				flag = o.Flags[len(o.Flags)-1]
			}
		}
		if flag == "" || !strings.Contains(help, flag+" ") {
			t.Errorf("help handoff: the option %s (%s) is missing:\n%s", name, flag, help)
		}
	}
}

func TestHandoffLevelOption(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, err := g.Parse([]string{"handoff", "2643", "--level", "advanced"})
	if err != nil {
		t.Fatalf("parse --level advanced: %v", err)
	}
	c := HandoffBody(A(r.Args))
	if c == nil || c.Level != "advanced" || c.Tool != nil || c.Model != nil {
		t.Fatalf("body for --level advanced: %+v", c)
	}

	r, err = g.Parse([]string{"handoff", "2643", "--level", "basic"})
	if err != nil {
		t.Fatalf("parse --level basic: %v", err)
	}
	if c := HandoffBody(A(r.Args)); c == nil || c.Level != "basic" {
		t.Fatalf("body for --level basic: %+v", c)
	}

	r, err = g.Parse([]string{"handoff", "2643", "--level", "max"})
	if err != nil {
		t.Fatalf("parse --level max: %v", err)
	}
	if c := HandoffBody(A(r.Args)); c == nil || c.Level != "max" {
		t.Fatalf("body for --level max: %+v", c)
	}

	for _, legacy := range []string{"helper", "agent", "coordinator", "coordinateur", "petite-main", "no-one-else", "invalid-tier"} {
		if _, err := g.Parse([]string{"handoff", "2643", "--level", legacy}); err == nil {
			t.Fatalf("expected parse error for legacy/unknown --level %q", legacy)
		}
	}
}
