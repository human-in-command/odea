package operations

// The share of context of the calling session in `odea moi` — the line, and
// the bounded wait for the measurement.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestContextLine(t *testing.T) {
	cases := []struct {
		name   string
		metric string
		want   string
	}{
		{"avec mesure", `{"model": "GLM-5.3", "context_used": 430000, "context_max": 1000000,
		  "percent": 43, "age_s": 30}`,
			"context: 43% (430 k / 1 M)"},
		{"mesure vieille", `{"context_used": 430000, "context_max": 1000000,
		  "percent": 43, "age_s": 7200}`,
			"context: 43% (430 k / 1 M) · measured 2 h ago"},
		{"âge en minutes", `{"context_used": 430000, "context_max": 1000000,
		  "percent": 43, "age_s": 745}`,
			"context: 43% (430 k / 1 M) · measured 12 min ago"},
		{"sans mesure", `null`, "context: no measurement (the tool does not give it)"},
		{"rien mesuré du contexte", `{"model": "GLM-5.3", "in_turn": true}`,
			"context: no measurement (the tool does not give it)"},
		{"cumul, jamais de pourcentage", `{"context_used": 870000, "nature": "cumulative",
		  "percent": null, "age_s": 700}`,
			"context: 870 k (cumulative) · measured 11 min ago"},
		{"fenêtre inconnue", `{"context_used": 870000, "percent": null}`,
			"context: 870 k (window unknown)"},
		{"échec dit sa raison", `{"state": "failed", "reason": "base locale muette", "age_s": 60}`,
			"context: measurement failed (base locale muette)"},
	}
	for _, c := range cases {
		rawResp := v3fake.Reply(t, sheet, pyjson.O("metrics", object(t, c.metric)))
		var resp apiv3.SessionCapabilitiesResponse
		_ = decodeRuntimeJSON(rawBytesOf(rawResp), &resp)
		if got := contextLine(resp.Metrics, nil); got != c.want {
			t.Errorf("%s : %q, veut %q", c.name, got, c.want)
		}
	}
	if got := contextLine(nil, errMeasureTimeout); got != "context: unknown (Odea did not answer)" {
		t.Errorf("délai : %q", got)
	}
}

// The identity does not say it twice: without a measurement, the `mesures`
// field of --json stays null and the line stays a single one.
func TestMeWithoutMetric(t *testing.T) {
	g := NewOnes(v3fake.Call(t, func(meth, path string, body any) (any, error) {
		return object(t, `{"metrics": null}`), nil
	}), &local.Identification{SessionID: 61, Code: "ralab", AgentType: "claude-code",
		Source: "ascendance", Detail: "process claude-code 1000"}, nil)
	g.raw = rawOf(g.call)
	s, err := g.self(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "session #61 \"ralab\" (claude-code) — recognized by ancestry (process claude-code 1000)\n" +
		"context: no measurement (the tool does not give it)"
	if s.Text != want {
		t.Errorf("texte :\n%q\nveut :\n%q", s.Text, want)
	}
}

// The spawned sessions still alive, under the context, with the command to
// terminate them; one not yet declared says so.
func TestMeLaunched(t *testing.T) {
	g := NewOnes(v3fake.Call(t, func(meth, path string, body any) (any, error) {
		return object(t, `{"metrics": null, "launched": [
		  {"action_id": 5106, "session_id": 2762, "code": "juteh", "role": "Dev lot 2",
		   "thread": {"id": 42, "subject": "Dev"}, "depuis_s": 3900, "declared": true,
		   "activite_s": 745},
		  {"action_id": 5110, "session_id": null, "code": null, "role": "Dev X", "thread": null,
		   "depuis_s": 30, "declared": false, "activite_s": null}]}`), nil
	}), &local.Identification{SessionID: 61, Code: "ralab", AgentType: "claude-code",
		Source: "ascendance", Detail: "process claude-code 1000"}, nil)
	g.raw = rawOf(g.call)
	s, err := g.self(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "session #61 \"ralab\" (claude-code) — recognized by ancestry (process claude-code 1000)\n" +
		"context: no measurement (the tool does not give it)\n" +
		"sessions spawned, still alive (2) — to terminate when their lot is delivered: odea terminate --action <n>\n" +
		"  #5106 \"Dev lot 2\" (#juteh) · thread 42 · spawned 1 h 05 ago · active 12 min ago\n" +
		"  #5110 \"Dev X\" · spawned just now · not declared yet"
	if s.Text != want {
		t.Errorf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
}

func TestAgo(t *testing.T) {
	for sec, want := range map[int64]string{10: "just now", 745: "12 min ago",
		3900: "1 h 05 ago", 3 * 86400: "3 d ago"} {
		if got := ago(sec); got != want {
			t.Errorf("ilYa(%d) : %q, veut %q", sec, got, want)
		}
	}
}

// A silent Odea is not waited for: the measurement hands back control at
// the end of the delay, the identity line is still served. Proven by
// ordering, without a stopwatch: the fake call stays blocked until the test
// releases it, after selfOf returns — if selfOf waited for the call, the test
// would not finish.
func TestTimingMeasure(t *testing.T) {
	before := timingMeasure
	timingMeasure = time.Millisecond
	defer func() { timingMeasure = before }()
	released := make(chan struct{})
	defer close(released)
	blocked := v3fake.Call(t, func(meth, path string, body any) (any, error) {
		<-released
		return object(t, `{"metrics": null}`), nil
	})
	g := NewOnes(blocked, &local.Identification{SessionID: 61}, nil)
	g.raw = rawOf(g.call)
	m, _, err := g.selfOf()
	if err != errMeasureTimeout || m != nil {
		t.Fatalf("soiDe : (%v, %v), veut (nil, errMesureDelai)", m, err)
	}
	if got := contextLine(nil, err); got != "context: unknown (Odea did not answer)" {
		t.Errorf("ligne : %q", got)
	}
}

func TestCompactSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0"}, {870, "870"}, {430000, "430 k"}, {966000, "966 k"},
		{999999, "999 k"}, {1000000, "1 M"}, {1230000, "1.2 M"}, {2500000, "2.5 M"},
		{10000000, "10 M"}, {100000000, "100 M"},
	}
	for _, c := range cases {
		if got := CompactSize(c.n); got != c.want {
			t.Errorf("TailleCompacte(%d) : %q, veut %q", c.n, got, c.want)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	cases := []struct {
		s    int64
		want string
	}{
		{300, "5 min"}, {745, "12 min"}, {3599, "59 min"},
		{3600, "1 h"}, {3900, "1 h 05"}, {7200, "2 h"},
	}
	for _, c := range cases {
		if got := HumanDuration(c.s); got != c.want {
			t.Errorf("DureeHumaine(%d) : %q, veut %q", c.s, got, c.want)
		}
	}
}

type trialContextTool struct {
	fakeTool
	used   int64
	model  string
	window int
}

func (o trialContextTool) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return &contract.LocalSession{Tool: o.Name(), Key: ref.SessionKey}, nil
}

func (o trialContextTool) ReadContext(*contract.LocalSession) (*contract.Context, error) {
	if o.used <= 0 {
		return nil, nil
	}
	return &contract.Context{Used: o.used, Nature: contract.NatureFill}, nil
}

func (trialContextTool) ReadContextCondition(*contract.LocalSession) string { return "" }

func (o trialContextTool) ReadModel(*contract.LocalSession) (string, error) {
	return o.model, nil
}

func (trialContextTool) ReadModelCondition(*contract.LocalSession) string { return "" }

func (o trialContextTool) CatalogModels() []contract.CatalogModel {
	if o.model == "" {
		return nil
	}
	return []contract.CatalogModel{{ID: o.model, Window: o.window}}
}

// At the very start of a session, before the connector's first periodic loop
// (`mesures: null` on Odea), `odea moi` reads the context directly from
// the local adapter if it already has it, or says "pas encore mesuré" rather
// than "l'outil ne la donne pas".
func TestMeLocalMetricOnFirstTurnAndFirstPollWait(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sessions := apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{v3fake.Session(61, "ralab", "cle-61")}}
	apiWithoutMetric := v3fake.SessionCall(t, func(meth, path string, body any, session int64) (any, error) {
		if path == "/api/v3/connector/sessions" {
			return v3fake.JSON(sessions), nil
		}
		return object(t, `{"metrics": null}`), nil
	})

	// 1. The local adapter already has the fill of the first model call (for example agy acp): `odea moi` immediately displays the real percentage and the tokens.
	svDirect := &Service{
		API:     apiWithoutMetric,
		Machine: fakeMachine{},
		Tools:   []contract.Tool{trialContextTool{used: 18845, model: "gemini-4-argon-high", window: 1_048_576}},
		Grammar: gr,
	}
	svDirect.APIRaw = rawAPI(svDirect.API)
	rep1 := callHandle(t, svDirect, wireRequest{
		V: int64(gr.Protocol), Command: "whoami", Args: commandArgs{},
		Hints: map[string]string{"ODEA_SESSION_ID": "61"},
	}, 0, false)
	want1 := "session #61 \"ralab\" (claude-code) — recognized by variable (ODEA_SESSION_ID)\n" +
		"context: 2% (18 k / 1 M)"
	if got := pyjson.Str(rep1.Get("output")); got != want1 {
		t.Fatalf("lecture locale directe :\nreçu : %q\nattendu : %q", got, want1)
	}

	// 2. The tool can measure the context, but no step has written any usage yet: `odea moi` says "pas encore mesuré (premier relevé en attente)".
	svWait := &Service{
		API:     apiWithoutMetric,
		Machine: fakeMachine{},
		Tools:   []contract.Tool{trialContextTool{used: 0}},
		Grammar: gr,
	}
	svWait.APIRaw = rawAPI(svWait.API)
	rep2 := callHandle(t, svWait, wireRequest{
		V: int64(gr.Protocol), Command: "whoami", Args: commandArgs{},
		Hints: map[string]string{"ODEA_SESSION_ID": "61"},
	}, 0, false)
	want2 := "session #61 \"ralab\" (claude-code) — recognized by variable (ODEA_SESSION_ID)\n" +
		"context: not measured yet (first reading pending)"
	if got := pyjson.Str(rep2.Get("output")); got != want2 {
		t.Fatalf("attente premier relevé :\nreçu : %q\nattendu : %q", got, want2)
	}

	// 3. Even without a local tool, if the Odea server already declares the capability as "yes" but `mesures` is still null, the message also says "pas encore mesuré".
	gCap := NewOnes(v3fake.Call(t, func(meth, path string, body any) (any, error) {
		return object(t, `{"metrics": null, "capabilities": {"odea/session.context.read": {"state": "yes"}}}`), nil
	}), &local.Identification{SessionID: 61, Code: "ralab", AgentType: "zcode", Source: "variable", Detail: "ODEA_SESSION_ID"}, nil)
	gCap.raw = rawOf(gCap.call)
	sCap, err := gCap.self(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want3 := "session #61 \"ralab\" (zcode) — recognized by variable (ODEA_SESSION_ID)\n" +
		"context: not measured yet (first reading pending)"
	if sCap.Text != want3 {
		t.Fatalf("capacité serveur oui sans mesure :\nreçu : %q\nattendu : %q", sCap.Text, want3)
	}
}

func TestWhoamiJSONAndLogsNeverLeakSessionProof(t *testing.T) {
	const proof = "proofSecretValue_0123456789ABCDEFabcdef"
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sessions := apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{v3fake.Session(61, "dalor", "k61")}}
	var logs []string
	sv := &Service{
		API: v3fake.SessionCall(t, func(meth, path string, body any, session int64) (any, error) {
			if path == "/api/v3/connector/sessions" {
				return v3fake.JSON(sessions), nil
			}
			return v3fake.Reply(t, sheet, pyjson.O("metrics", nil)), nil
		}),
		Machine: fakeMachine{},
		Grammar: gr,
		Journal: func(m string) { logs = append(logs, m) },
	}
	sv.APIRaw = rawAPI(sv.API)
	type jsonWireRequest struct {
		V       int64             `json:"v"`
		Command string            `json:"command"`
		Args    commandArgs       `json:"args"`
		JSON    bool              `json:"json"`
		Hints   map[string]string `json:"hints,omitempty"`
	}
	for _, asJSON := range []bool{false, true} {
		rep := callHandle(t, sv, jsonWireRequest{
			V:       int64(gr.Protocol),
			Command: "whoami",
			Args:    commandArgs{},
			JSON:    asJSON,
			Hints:   map[string]string{"ODEA_SESSION_ID": "61", "ODEA_SESSION_PROOF": proof},
		}, 0, false)
		raw, _ := json.Marshal(rep)
		if strings.Contains(string(raw), proof) {
			t.Fatalf("whoami (json=%v) leaked ODEA_SESSION_PROOF: %s", asJSON, raw)
		}
	}
	errRep := callHandle(t, sv, jsonWireRequest{
		V:       int64(gr.Protocol),
		Command: "whoami",
		Args:    commandArgs{},
		JSON:    true,
		Hints:   map[string]string{"ODEA_SESSION_ID": "999", "ODEA_SESSION_PROOF": proof},
	}, 0, false)
	rawErr, _ := json.Marshal(errRep)
	if strings.Contains(string(rawErr), proof) {
		t.Fatalf("whoami error leaked ODEA_SESSION_PROOF: %s", rawErr)
	}
	for _, l := range logs {
		if strings.Contains(l, proof) {
			t.Fatalf("service journal leaked ODEA_SESSION_PROOF: %s", l)
		}
	}
}

func TestHandleEnforcesSessionProtection(t *testing.T) {
	const proof = "proof-of-session-61"
	gram, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sessions := apiv3.ConnectorSessionsResponse{Sessions: []apiv3.Session{v3fake.Session(61, "dalor", "k61")}}
	svc := &Service{
		API: v3fake.SessionCall(t, func(meth, path string, body any, session int64) (any, error) {
			if path == "/api/v3/connector/sessions" {
				return v3fake.JSON(sessions), nil
			}
			return v3fake.Reply(t, sheet, pyjson.O("metrics", nil)), nil
		}),
		Machine: fakeMachine{},
		Grammar: gram,
		Protection: func(sid int64) local.ProtectionState {
			if sid == 61 {
				return local.ProtectionState{Status: local.ProtectionProtected, Proof: proof}
			}
			return local.ProtectionState{Status: local.ProtectionNone}
		},
	}
	svc.APIRaw = rawAPI(svc.API)
	type wireReq struct {
		V       int64             `json:"v"`
		Command string            `json:"command"`
		Args    commandArgs       `json:"args"`
		Session string            `json:"session,omitempty"`
		Hints   map[string]string `json:"hints,omitempty"`
	}
	refused := callHandle(t, svc, wireReq{
		V: int64(gram.Protocol), Command: "whoami", Args: commandArgs{}, Session: "dalor",
	}, 0, false)
	if got, _ := pyjson.Int(refused.Get("code")); int(got) != grammar.REFUSAL {
		t.Fatalf("without proof: code=%d, want %d (%v)", got, grammar.REFUSAL, refused)
	}
	if out := pyjson.Str(refused.Get("output")); !strings.Contains(out, "session_proof_required") {
		t.Fatalf("without proof: output=%q", out)
	}
	admitted := callHandle(t, svc, wireReq{
		V: int64(gram.Protocol), Command: "whoami", Args: commandArgs{},
		Hints: map[string]string{"ODEA_SESSION_ID": "61", "ODEA_SESSION_PROOF": proof},
	}, 0, false)
	if got, _ := pyjson.Int(admitted.Get("code")); int(got) != grammar.OK {
		t.Fatalf("with proof: code=%d, want %d (%v)", got, grammar.OK, admitted)
	}
	svc.Protection = func(int64) local.ProtectionState {
		return local.ProtectionState{Status: local.ProtectionUnreadable}
	}
	unreadable := callHandle(t, svc, wireReq{
		V: int64(gram.Protocol), Command: "whoami", Args: commandArgs{},
		Hints: map[string]string{"ODEA_SESSION_ID": "61", "ODEA_SESSION_PROOF": proof},
	}, 0, false)
	if got, _ := pyjson.Int(unreadable.Get("code")); int(got) != grammar.REFUSAL {
		t.Fatalf("unreadable secrets: code=%d, want %d (%v)", got, grammar.REFUSAL, unreadable)
	}
	if out := pyjson.Str(unreadable.Get("output")); !strings.Contains(out, local.CodeSessionSecretsUnreadable) {
		t.Fatalf("unreadable secrets: output=%q", out)
	}
}
