package connector

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func s(v string) *string { return &v }
func i(v int64) *int64   { return &v }
func b(v bool) *bool     { return &v }

// The sobriety of sends (`mesure_a_envoyer`, `a_redire`), case by case.
func TestRestraint(t *testing.T) {
	base := &Metrics{Model: s("opus"), ContextUsed: i(100000), InTurn: b(false)}
	cases := []struct {
		name     string
		lastOne  *Metrics
		fresh    *Metrics
		since    float64
		expected bool
	}{
		{"rien de neuf", base, &Metrics{}, 0, false},
		{"jamais envoyée", nil, base, 0, true},
		{"même", base, &Metrics{Model: s("opus"), ContextUsed: i(105000), InTurn: b(false)}, 30, false},
		{"seuil absolu", base, &Metrics{Model: s("opus"), ContextUsed: i(110000), InTurn: b(false)}, 30, true},
		{"seuil relatif", base, &Metrics{Model: s("opus"), ContextUsed: i(104000), ContextMax: i(200000), InTurn: b(false)}, 30, true},
		{"modèle", base, &Metrics{Model: s("sonnet"), ContextUsed: i(100000), InTurn: b(false)}, 0, true},
		{"contexte perdu", base, &Metrics{Model: s("opus"), InTurn: b(false)}, 0, true},
		{"rappel en tour", &Metrics{Model: s("opus"), InTurn: b(true)}, &Metrics{Model: s("opus"), InTurn: b(true)}, 61, true},
		{"en tour récent", &Metrics{Model: s("opus"), InTurn: b(true)}, &Metrics{Model: s("opus"), InTurn: b(true)}, 59, false},
	}
	for _, c := range cases {
		if got := MetricToSend(c.lastOne, c.fresh, c.since); got != c.expected {
			t.Errorf("%s : %v", c.name, got)
		}
	}
	p, a := ToOrderedDeclaration(map[string]contract.State{"odea/session.busy.read": contract.Yes{Via: "x", Reliability: "observe"}})
	e1 := &Item{SessionID: i(61), Tool: "claude-code", Version: "2.1", Present: p, Missing: a, Metrics: base}
	e2 := *e1
	if !ToRepeat(nil, e1, 0) || ToRepeat(e1, &e2, 10) || !ToRepeat(e1, &e2, 120) {
		t.Error("a_redire : fraîcheur")
	}
	e2.Version = "2.2"
	if !ToRepeat(e1, &e2, 10) {
		t.Error("a_redire : version")
	}
	zeroID, _ := json.Marshal((&Item{SessionID: i(0), Tool: "claude-code", Present: p, Missing: a, Metrics: &Metrics{}}).View())
	if !strings.Contains(string(zeroID), `"session_id":0,`) {
		t.Errorf("zero session_id omitted or mangled: %s", zeroID)
	}
	nilID, _ := json.Marshal((&Item{SessionID: nil, Tool: "claude-code", Present: p, Missing: a, Metrics: &Metrics{}}).View())
	if !strings.Contains(string(nilID), `"session_id":null,`) {
		t.Errorf("nil session_id must serialize as null: %s", nilID)
	}
}

func TestChoicesAndRules(t *testing.T) {
	cfg, _ := pyjson.Load([]byte(`{"tools": {"claude-code": "confirmed", "zcode": "bizarre"},
		"roots": {"/a": "confirmed", "/c": "excluded"}, "tool_accounts": {}, "version": "v1", "machine": "host"}`))
	ch := ReadChoices(servedConfig(cfg))
	if ChosenState(ch, "tools", "claude-code") != "confirmed" || ChosenState(ch, "tools", "zcode") != "detected" {
		t.Errorf("%v", ch)
	}
	r := EffectiveRules(&contract.Rules{Roots: []string{"/a", "/b", "/c"}}, ch)
	if len(r.Roots) != 1 || r.Roots[0] != "/a" || len(r.ToConfirm) != 1 || r.ToConfirm[0] != "/b" ||
		len(r.Excluded) != 1 || len(r.Candidates) != 3 {
		t.Errorf("%+v", r)
	}
	if OutsideRootsExcluded("/c/x", r) || !OutsideRootsExcluded("/d", r) || EffectiveRules(nil, ch) != nil {
		t.Error("hors racines exclues")
	}
	if gotHide := Hide("anthropic:6bc3abcd:14a8efgh"); gotHide == nil || *gotHide != "anthropic:6bc3…:14a8…" || Hide("") != nil {
		t.Error("masquer")
	}
	conf, _ := config.DecodeConfig([]byte(`{"tools": {"zcode": false}, "metrics": {"toutes_les_s": 2}}`))
	if l := IgnoredSettings(conf); len(l) != 1 {
		t.Errorf("%v", l)
	}
	if m := MetricsConf(conf); m == nil || *m != MinMetricsTickS {
		t.Errorf("%v", m)
	}
	cut, _ := config.DecodeConfig([]byte(`{"metrics": false}`))
	if MetricsConf(cut) != nil {
		t.Error("mesures coupées")
	}
}

// The date of the value leaves with it in the send, and a date alone does
// not make a send.
func TestMeasuredAtInSend(t *testing.T) {
	m := &Metrics{ContextUsed: i(870000), MeasuredAt: s("2026-10-03T23:42:53.765Z")}
	v := m.View()
	if v.MeasuredFor == nil || *v.MeasuredFor != "2026-10-03T23:42:53.765Z" {
		t.Errorf("mesure_du : %v", v.MeasuredFor)
	}
	if v.ContextUsed == nil || *v.ContextUsed != 870000 {
		t.Errorf("contexte_utilise : %v", v.ContextUsed)
	}
	if (&Metrics{MeasuredAt: s("2026-10-03T23:42:53.765Z")}).empty() {
		t.Error("une date seule reste une mesure vide : rien à envoyer")
	}
	if (&Metrics{ContextUsed: i(1)}).View().MeasuredFor != nil {
		t.Error("sans date, le champ est absent")
	}
}

// The measured reasoning level leaves with the measurement, and its change
// makes a send.
func TestReasoningInSend(t *testing.T) {
	m := &Metrics{Model: s("GLM-5.3"), Reasoning: s("max")}
	v := m.View()
	if v.Reasoning == nil || *v.Reasoning != "max" {
		t.Errorf("raisonnement : %v", v.Reasoning)
	}
	if (&Metrics{Model: s("GLM-5.3")}).View().Reasoning != nil {
		t.Error("non mesuré, le champ est absent")
	}
	if (&Metrics{Reasoning: s("max")}).empty() {
		t.Error("un niveau mesuré est une mesure")
	}
	if !MetricToSend(&Metrics{Model: s("GLM-5.3"), Reasoning: s("high")}, m, 0) {
		t.Error("niveau changé : envoi")
	}
	if MetricToSend(&Metrics{Model: s("GLM-5.3"), Reasoning: s("max")}, m, 0) {
		t.Error("même niveau : pas d'envoi")
	}
}

// The level requested at spawn, read from the action's parameters — a short
// word; everything else counts as "the tool's default".
func TestRequestedReasoning(t *testing.T) {
	cases := map[any]string{"max": "max", " high ": "high", "x-high_2": "x-high_2", nil: "", "": "",
		"a b": "", "--model": "", 3: "", strings.Repeat("a", 41): ""}
	for v, expected := range cases {
		raw, _ := json.Marshal(map[string]any{"reasoning": v})
		p, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)
		if got := requestedReasoning(p.Reasoning); got != expected {
			t.Errorf("%v : %q, attendu %q", v, got, expected)
		}
	}
	if requestedReasoning("") != "" {
		t.Error("absent : le défaut")
	}
}

// The isolation requested at spawn — "worktree" only; everything else
// (absent, none, malformed) counts as the default: on the repository.
func TestRequestedIsolation(t *testing.T) {
	cases := map[any]string{"worktree": "worktree", " worktree ": "worktree", "aucune": "", "": "", nil: "",
		"autre": "", 3: ""}
	for v, expected := range cases {
		raw, _ := json.Marshal(map[string]any{"isolation": v})
		p, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](raw)
		if got := requestedIsolation(p.Isolation); got != expected {
			t.Errorf("%v : %q, attendu %q", v, got, expected)
		}
	}
	if requestedIsolation("") != "" {
		t.Error("absent : sur le dépôt")
	}
}

func TestLocalDetectionUsesEnglishKeys(t *testing.T) {
	tool := &compatFakeTool{
		name: "claude-code",
		inst: &contract.Installation{Tool: "claude-code", Binary: "/usr/bin/claude", Version: "2.1.250"},
	}
	c := &Connector{
		Conf:          &config.MachineConfig{},
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{tool},
		Providers:     []contract.Provider{keyedProvider{"k:1", "claude-code"}},
		Journal:       func(string) {},
		choices:       ReadChoices(apiv3.ConnectorConfigResponse{}),
		states:        map[string]string{"claude-code": "confirmed"},
		installations: map[string]*contract.Installation{},
		repos:         map[string]repos{},
	}
	det := LocalDetection(c)
	raw, err := json.Marshal(det)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := pyjson.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	d := pyjson.Obj(loaded)
	for _, key := range []string{"system", "machine_adapter", "machine", "inventory", "installations", "sessions", "accounts"} {
		if !d.Has(key) {
			t.Fatalf("missing top-level key %q in LocalDetection: %s", key, pyjson.Dumps(d, -1))
		}
	}
	for _, oldKey := range []string{"systeme", "adaptateur_machine", "inventaire", "tool_accounts"} {
		if d.Has(oldKey) {
			t.Fatalf("unexpected French top-level key %q in LocalDetection", oldKey)
		}
	}
	inst := pyjson.Obj(pyjson.Obj(d.Get("installations")).Get("claude-code"))
	if inst == nil {
		t.Fatalf("missing claude-code installation in %s", pyjson.Dumps(d, -1))
	}
	for _, key := range []string{"state", "binary", "version", "present", "missing", "repositories", "stale"} {
		if !inst.Has(key) {
			t.Fatalf("missing installation key %q: %s", key, pyjson.Dumps(inst, -1))
		}
	}
	if inst.Get("state") != "confirmed" {
		t.Fatalf("state = %v, want confirmed", inst.Get("state"))
	}
	accs := pyjson.List(d.Get("accounts"))
	if len(accs) != 1 {
		t.Fatalf("accounts = %v, want 1", accs)
	}
	acc := pyjson.Obj(accs[0])
	for _, key := range []string{"provider", "label", "state", "identifier", "present", "missing"} {
		if !acc.Has(key) {
			t.Fatalf("missing account key %q: %s", key, pyjson.Dumps(acc, -1))
		}
	}
	if acc.Get("state") != "detected" {
		t.Fatalf("account state = %v, want detected", acc.Get("state"))
	}
}
