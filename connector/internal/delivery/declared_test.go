package delivery

// A session no hook declares (cursor-agent -p) is declared by the connector
// itself, which spawned it.

import (
	"strings"
	"testing"
	"unicode/utf8"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestDeclareLaunched(t *testing.T) {
	a, j := trialWelcome(t, &fakeTool{name: "cursor-agent"})
	d, err := a.DeclareLaunched(contract.Signal{Tool: "cursor-agent", Key: "3c5d7e9f-aaaa-4bbb-8ccc-0123456789ab",
		Cwd: "/home/alice/demo-ops", Role: "relecteur", Source: "startup"})
	if err != nil {
		t.Fatal(err)
	}
	if d.SessionID != 61 || d.Code != "dalor" || !strings.Contains(d.Welcome, "FICHE") || d.Served ||
		!strings.Contains(d.Wakeup, "delivery disabled") {
		t.Fatalf("%+v", d)
	}
	// Found in an onboarding trial: the spawned session reads its "Réveil"
	// line too, after the welcome sheet — not only the connector's log.
	if i, k := strings.Index(d.Welcome, "FICHE"), strings.Index(d.Welcome, d.Wakeup); k < 0 || k < i {
		t.Fatalf("Réveil absent de l'accueil, ou avant la fiche :\n%s", d.Welcome)
	}
	if len(*j) != 1 {
		t.Fatalf("%d déclarations", len(*j))
	}
	c, _ := (*j)[0][2].(map[string]any)
	if c["agent_type"] != "cursor-agent" || c["session_key"] != "3c5d7e9f-aaaa-4bbb-8ccc-0123456789ab" ||
		c["repo"] != "demo-ops" || c["role"] != "relecteur" {
		t.Fatalf("corps %#v", c)
	}
	if _, hasPaused := c["push_paused"]; hasPaused {
		t.Fatalf("corps %#v", c)
	}
	if _, hasAction := c["action"]; hasAction {
		t.Fatalf("action sans lancement : %#v", c)
	}
}

// The number of the spawn action leaves in the declaration — Odea attaches
// the session as soon as it is declared.
func TestDeclareLaunchedAction(t *testing.T) {
	a, j := trialWelcome(t, &fakeTool{name: "cursor-agent"})
	if _, err := a.DeclareLaunched(contract.Signal{Tool: "cursor-agent", Key: "3c5d7e9f-aaaa-4bbb-8ccc-0123456789ab",
		Cwd: "/home/alice/demo-ops", Source: "startup", Action: 1050}); err != nil {
		t.Fatal(err)
	}
	b, _ := encodeJSON((*j)[0][2])
	m, _ := rawObjectMap(b)
	if n, ok := jsonInt(m["action"]); !ok || n != 1050 {
		t.Fatalf("corps %s", string(b))
	}
}

// The signal of a hook shim carries the spawn and the job; unreadable, they
// are ignored, never a refusal.
func TestReadWelcomeAction(t *testing.T) {
	a, _ := trialWelcome(t, &fakeTool{name: "cursor-agent"})
	base := func() map[string]any {
		return map[string]any{"outil": "cursor-agent", "cle": "3c5d7e9f-aaaa-4bbb-8ccc-0123456789ab", "pid": 42,
			"cwd": "/d"}
	}
	m := base()
	m["action"], m["job"] = 1050, "3c5d7e9f"
	s, err := a.ReadWelcome(m)
	if err != nil || s.Action != 1050 || s.Job != "3c5d7e9f" {
		t.Fatalf("%+v %v", s, err)
	}
	for _, v := range []any{"1050", true, -3, 1.5} {
		m = base()
		m["action"] = v
		if s, err := a.ReadWelcome(m); err != nil || s.Action != 0 {
			t.Errorf("%v : %+v %v", v, s, err)
		}
	}
	s.Action = 0
	if DeclarationBody(s, "d", contract.System{}, nil).Action != 0 {
		t.Error("action nulle dans la déclaration")
	}
}

func TestReadWelcomeCutsRoleAtSharedLimit(t *testing.T) {
	welcome, _ := trialWelcome(t, &fakeTool{name: "cursor-agent"})
	for _, size := range []int{apiv3.RoleMaxLen, apiv3.RoleMaxLen + 1, 80} {
		m := map[string]any{"outil": "cursor-agent", "cle": "3c5d7e9f-aaaa-4bbb-8ccc-0123456789ab", "pid": 42,
			"cwd": "/d", "role": strings.Repeat("é", size)}
		signal, err := welcome.ReadWelcome(m)
		if err != nil {
			t.Fatal(err)
		}
		want := min(size, apiv3.RoleMaxLen)
		if got := utf8.RuneCountInString(signal.Role); got != want || signal.Role != strings.Repeat("é", want) {
			t.Fatalf("role of %d characters read as %d characters, want %d", size, got, want)
		}
	}
}
