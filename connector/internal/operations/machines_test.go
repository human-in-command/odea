package operations

import (
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// `odea terminer` accepts a role (spaces, accents) besides a number or a
// code — the HTTP path must escape it (`url.PathEscape`), not leave it raw:
// an unescaped space or accent makes the HTTP request unreadable
// (`http.NewRequest` fails on the space). Pure unit test: no network, a fake
// `Call` just captures the requested path.
func TestTerminateEscapesPath(t *testing.T) {
	var path string
	g := &Operations{call: v3fake.Call(t, func(method, c string, body any) (any, error) {
		path = c
		return nil, nil
	})}
	g.raw = rawOf(g.call)
	if _, err := g.finish(A{"session": grammar.Str("essai lancement 307")}, nil); err != nil {
		t.Fatal(err)
	}
	const want = "/api/v3/sessions/essai%20lancement%20307/terminate"
	if path != want {
		t.Errorf("chemin = %q, veut %q", path, want)
	}

	// An accented role: the UTF-8 bytes of the accent must also be
	// percent-escaped (never left raw in the URL).
	if _, err := g.finish(A{"session": grammar.Str("testé")}, nil); err != nil {
		t.Fatal(err)
	}
	const wantAccent = "/api/v3/sessions/test%C3%A9/terminate"
	if path != wantAccent {
		t.Errorf("chemin = %q, veut %q", path, wantAccent)
	}
}

// `odea terminer --action <n>` designates a never declared spawn by its
// action; a session and an action at once, or neither, are refused before
// any call.
func TestTerminateByAction(t *testing.T) {
	var method, path string
	calls := 0
	g := &Operations{call: v3fake.Call(t, func(m, c string, body any) (any, error) {
		method, path = m, c
		calls++
		return pyjson.O("action", pyjson.O("id", int64(140), "state", "requested"), "action_id", int64(140)), nil
	})}
	g.raw = rawOf(g.call)
	s, err := g.finish(A{"action": grammar.Int64(135)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v3/actions/135/terminate" {
		t.Errorf("appel = %s %s", method, path)
	}
	if !strings.Contains(s.Text, "action 135") || !strings.Contains(s.Text, "action 140") {
		t.Errorf("texte : %q", s.Text)
	}

	// proof by the negative: no call when the designation is ambiguous
	calls = 0
	for name, a := range map[string]A{
		"les deux": {"session": grammar.Str("12"), "action": grammar.Int64(135)},
		"aucune":   {},
	} {
		if _, err := g.finish(a, nil); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if calls != 0 {
		t.Errorf("%d appel(s) malgré le refus", calls)
	}

	// the call by session does not change
	if _, err := g.finish(A{"session": grammar.Str("12")}, nil); err != nil || path != "/api/v3/sessions/12/terminate" {
		t.Errorf("session : %v %s", err, path)
	}
}

// `odea lancer` carries the model; without it, the body is the previous
// one. Never a mode, the option no longer exists.
func TestLaunchModelWithoutMode(t *testing.T) {
	var body *pyjson.Object
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) {
		body = asBody(x)
		return v3fake.Spawn(9), nil
	})}
	g.raw = rawOf(g.call)
	a := A{"thread": grammar.Int64(3), "machine": grammar.Str("host"), "tool": grammar.Str("cursor-agent"), "repo": grammar.Str("ws"), "role": grammar.Str("r"),
		"model": grammar.Str("gpt-5.3-codex")}
	if _, err := g.launch(a, nil); err != nil {
		t.Fatal(err)
	}
	if body.Get("model") != "gpt-5.3-codex" || body.Has("mode") {
		t.Fatalf("corps %s", pyjson.Dumps(body, -1))
	}
	delete(a, "model")
	if _, err := g.launch(a, nil); err != nil {
		t.Fatal(err)
	}
	if body.Has("model") || body.Has("mode") {
		t.Fatalf("sans choix : %s", pyjson.Dumps(body, -1))
	}
}

// The output quotes the brief's message when the server returns it; without
// it (no brief, old server), it does not change.
func TestLaunchQuotesBrief(t *testing.T) {
	rendered := v3fake.Spawn(9)
	thread, brief812 := int64(3), int64(812)
	rendered.ThreadID, rendered.BriefMessageID = &thread, &brief812
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) { return rendered, nil })}
	g.raw = rawOf(g.call)
	a := A{"thread": grammar.Int64(3), "machine": grammar.Str("host"), "tool": grammar.Str("claude-code"), "repo": grammar.Str("ws"), "role": grammar.Str("r")}
	brief := "Relis le diff."
	s, err := g.launch(a, &brief)
	if err != nil {
		t.Fatal(err)
	}
	const want = "ok spawn requested (action 9, requested): claude-code on host, role \"r\"; " +
		"the session will join thread 3; brief posted at msg 812\n" +
		// the follow-up command, with the action number.
		"next: once its lot is delivered, keep it idle while feedback or follow-up is possible; " +
		"once the subject is closed, terminate it (odea terminate --action 9) and close the thread"
	if s.Text != want {
		t.Fatalf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
	rendered.BriefMessageID = nil
	if s, _ = g.launch(a, nil); strings.Contains(s.Text, "brief") {
		t.Fatalf("sans brief : %q", s.Text)
	}
}

// --nouveau-fil opens the thread (POST /api/v3/sessions/launch); <fil> and
// --nouveau-fil together, or neither, do not leave.
func TestLaunchNewThread(t *testing.T) {
	var method, path string
	var body *pyjson.Object
	calls := 0
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) {
		method, path = m, c
		body = asBody(x)
		calls++
		reply := v3fake.Spawn(9)
		thread := int64(42)
		reply.ThreadID = &thread
		return reply, nil
	})}
	g.raw = rawOf(g.call)
	a := A{"machine": grammar.Str("host"), "tool": grammar.Str("cursor-agent"), "repo": grammar.Str("ws"), "role": grammar.Str("Lot 602"),
		"new_thread": grammar.Str("Lot 602"), "goal": grammar.Str("le fil du lot")}
	s, err := g.launch(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v3/sessions/launch" {
		t.Fatalf("appel = %s %s", method, path)
	}
	nf := pyjson.Obj(body.Get("new_thread"))
	if nf == nil || nf.Get("subject") != "Lot 602" || nf.Get("goal") != "le fil du lot" {
		t.Fatalf("corps %s", pyjson.Dumps(body, -1))
	}
	if body.Has("thread_id") {
		t.Fatalf("le corps ne porte pas le fil : %s", pyjson.Dumps(body, -1))
	}
	if !strings.Contains(s.Text, "thread 42 opened") || !strings.Contains(s.Text, "action 9") {
		t.Fatalf("texte : %q", s.Text)
	}

	calls = 0
	for name, cases := range map[string]A{
		"les deux": {"thread": grammar.Int64(35), "new_thread": grammar.Str("Lot 602"), "machine": grammar.Str("s"), "tool": grammar.Str("o"),
			"repo": grammar.Str("d"), "role": grammar.Str("r")},
		"aucun":    {"machine": grammar.Str("s"), "tool": grammar.Str("o"), "repo": grammar.Str("d"), "role": grammar.Str("r")},
		"but seul": {"thread": grammar.Int64(35), "goal": grammar.Str("x"), "machine": grammar.Str("s"), "tool": grammar.Str("o"), "repo": grammar.Str("d"), "role": grammar.Str("r")},
	} {
		if _, err := g.launch(cases, nil); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if calls != 0 {
		t.Errorf("%d appel(s) malgré le refus", calls)
	}
}

// `agora postes` says, under each installation that spawns, the model that
// leaves without --modele — Odea's (`modele_agora`, set by the server) and
// the tool's (`defaut` of the declared catalogue), or the tool's alone. An
// installation that does not spawn has no such line.
func TestMachinesModelWithoutModel(t *testing.T) {
	const response = `{"machines": [{"machine": "host", "connector": {"version": "1.4", "alive": true},
	  "sessions": [], "installations": [
	    {"tool": "zcode", "version": "2.0", "state": "confirmed",
	     "capabilities": {"odea/host.session.spawn": {"state": "yes"}},
	     "declaration": {"models": [{"id": "GLM-5.3", "default": true}, {"id": "GLM-5.3-Flash"}]},
	     "agora_model": "GLM-5.3-Flash"},
	    {"tool": "cursor-agent", "version": "1.1", "state": "confirmed",
	     "capabilities": {"odea/host.session.spawn": {"state": "yes"}},
	     "declaration": {"models": ["auto", {"id": "gpt-6", "default": true}]},
	     "agora_model": null},
	    {"tool": "cursor-ide", "version": "3.0", "state": "confirmed",
	     "capabilities": {"odea/host.session.spawn": {"state": "no", "reason": "l'IDE"}},
	     "declaration": {}, "agora_model": null}]}]}`
	v, err := pyjson.Load([]byte(response))
	if err != nil {
		t.Fatal(err)
	}
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) {
		if c != "/api/v3/machines" {
			return nil, errTest("not_served")
		}
		return v, nil
	})}
	g.raw = rawOf(g.call)
	s, err := g.machines(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "host · connector v1.4 alive · tools: zcode 2.0, cursor-agent 1.1, cursor-ide 3.0 · 0 session(s)\n" +
		"  zcode · model without --model: GLM-5.3-Flash (Odea default); tool default: GLM-5.3\n" +
		"  cursor-agent · model without --model: gpt-6 (tool default)"
	if s.Text != want {
		t.Errorf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
}

// `agora postes --modeles` details the models sorted from the lightest to
// the strongest according to the server's `descriptions_modeles`, grouping
// the effort variants of a same base model.
func TestMachinesModelCatalog(t *testing.T) {
	const response = `{"machines": [{"machine": "host", "connector": {"version": "1.4", "alive": true},
	  "sessions": [], "installations": [
	    {"tool": "gemini", "version": "2.0.19", "state": "confirmed",
	     "capabilities": {"odea/host.session.spawn": {"state": "yes"}},
	     "declaration": {"models": [
	       {"id": "gemini-4-carbon-medium", "window": 1000000},
	       {"id": "gemini-4-carbon-high", "window": 1000000},
	       {"id": "gemini-4-neon-medium", "default": true, "window": 1000000},
	       {"id": "gemini-4-neon-high", "window": 1000000},
	       {"id": "gemini-4-hydrogen", "window": 1000000}
	     ]},
	     "agora_model": "gemini-4-neon-medium",
	     "model_descriptions": {
	       "gemini-4-hydrogen": {"rank": 10, "cost": "€", "benchmark": "≈ Haiku", "description": "Léger & rapide."},
	       "gemini-4-neon-medium": {"rank": 20, "cost": "€€", "benchmark": "≈ Sonnet", "description": "Polyvalent au milieu."},
	       "gemini-4-carbon-medium": {"rank": 30, "cost": "€€€", "benchmark": "≈ Opus", "description": "Poids lourd."}
	     }}]}]}`
	v, err := pyjson.Load([]byte(response))
	if err != nil {
		t.Fatal(err)
	}
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) {
		if c != "/api/v3/machines" {
			return nil, errTest("not_served")
		}
		return v3fake.Unserved(v, "cost", "benchmark", "description"), nil
	})}
	g.raw = rawOf(g.call)
	s, err := g.machines(A{"models": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = "host · connector v1.4 alive · tools: gemini 2.0.19 · 0 session(s)\n" +
		"  gemini · model without --model: gemini-4-neon-medium (Odea default); tool default: gemini-4-neon-medium\n" +
		"    - gemini-4-hydrogen [≈ Haiku · € · 1 M] — Léger & rapide.\n" +
		"    - gemini-4-neon-{medium,high} [★ Odea default · ≈ Sonnet · €€ · 1 M] — Polyvalent au milieu.\n" +
		"    - gemini-4-carbon-{medium,high} [≈ Opus · €€€ · 1 M] — Poids lourd."
	if s.Text != want {
		t.Errorf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
}

// `agora postes` says "en retard" of a machine when the served version has
// no binary for its platform — the incident behind it (four releases without
// Windows, a Windows machine stuck on an old one) is no longer silent. The
// version must be meant for it: a version first set for one server does not
// alert it.
func TestLateMachines(t *testing.T) {
	cases := []struct {
		name     string
		machines string
		manifest string
		want     string
	}{
		{"cible absente",
			`{"machines": [{"machine": "demo", "system": {"os": "windows", "version": "11", "arch": "amd64"},
			   "connector": {"version": "0.1.92", "alive": true}, "sessions": [], "installations": []}]}`,
			`{"version": "0.1.96", "targets": {"linux-amd64": {"sha256": "x"}}}`,
			"demo (windows 11) · connector v0.1.92 alive · behind: no windows-amd64 binary in 0.1.96 · tools: none · 0 session(s)"},
		{"restreinte ailleurs",
			`{"machines": [{"machine": "demo", "system": {"os": "windows", "version": "11", "arch": "amd64"},
			   "connector": {"version": "0.1.92", "alive": true}, "sessions": [], "installations": []}]}`,
			`{"version": "0.1.96", "machines": ["host"], "targets": {"linux-amd64": {"sha256": "x"}}}`,
			"demo (windows 11) · connector v0.1.92 alive · tools: none · 0 session(s)"},
		// uname's arch (x86_64) is brought back to amd64: a Linux served by
		// linux-amd64 is not alerted (a false positive caught for real)
		{"linux x86_64 servi, pas d'alerte",
			`{"machines": [{"machine": "host", "system": {"os": "linux", "version": "Ubuntu 24.04", "arch": "x86_64"},
			   "connector": {"version": "0.1.98", "alive": true}, "sessions": [], "installations": []}]}`,
			`{"version": "0.1.98", "targets": {"linux-amd64": {"sha256": "x"}, "windows-amd64": {"sha256": "y"}}}`,
			"host (linux Ubuntu 24.04) · connector v0.1.98 alive · tools: none · 0 session(s)"},
	}
	for _, c := range cases {
		p, err := pyjson.Load([]byte(c.machines))
		if err != nil {
			t.Fatal(err)
		}
		m, err := pyjson.Load([]byte(c.manifest))
		if err != nil {
			t.Fatal(err)
		}
		g := &Operations{call: v3fake.Call(t, func(method, path string, x any) (any, error) {
			if strings.Contains(path, "/versions") {
				return m, nil
			}
			return p, nil
		})}
		g.raw = rawOf(g.call)
		s, err := g.machines(A{}, nil)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		if s.Text != c.want {
			t.Errorf("%s :\n%s\nveut :\n%s", c.name, s.Text, c.want)
		}
	}
}

// The predicate alone — present, absent, restricted to another machine,
// restricted to its own without its target, no served version.
func TestLate(t *testing.T) {
	served := v3fake.Manifest("0.1.96", map[string]string{"linux-amd64": "x", "windows-amd64": "y"})
	restricted := v3fake.Manifest("0.1.98", map[string]string{"linux-amd64": "x"})
	restricted.Machines = &[]string{"host", "demo"}
	nullMachines := pyjson.O("version", "0.1.98", "machines", nil,
		"targets", pyjson.O("linux-amd64", pyjson.O("sha256", "x")))
	cases := []struct {
		name    string
		served  any
		target  string
		machine string
		want    string
	}{
		{"cible présente", served, "windows-amd64", "demo", ""},
		{"cible absente", served, "darwin-arm64", "nomade", "no darwin-arm64 binary in 0.1.96"},
		{"restreinte ailleurs", restricted, "windows-amd64", "nomade", ""},
		{"restreinte à lui sans sa cible", restricted, "windows-amd64", "demo",
			"no windows-amd64 binary in 0.1.98"},
		{"machines null", nullMachines, "windows-amd64", "demo", ""},
		{"rien de servi", nil, "windows-amd64", "demo", ""},
		{"cible inconnue", served, "", "demo", ""},
	}
	for _, c := range cases {
		var offered *apiv3.OnboardingVersions
		if c.served != nil {
			rawOffered := v3fake.Reply(t, "GET /api/v3/onboarding/agora/versions", c.served)
			var sv apiv3.OnboardingVersions
			decodeOnboardingVersionsRaw(rawBytesOf(rawOffered), &sv)
			offered = &sv
		}
		if seen := Late(offered, c.target, c.machine); seen != c.want {
			t.Errorf("%s : %q, veut %q", c.name, seen, c.want)
		}
	}
}

// The target of a machine from its declared system — uname's arch (x86_64,
// aarch64) is brought back to the vocabulary of targets (amd64, arm64): a
// Linux x86_64 machine is not alerted by a manifest that serves linux-amd64
// (a false positive caught for real by the supervisor).
func TestTargetOf(t *testing.T) {
	cases := []struct {
		sy   *pyjson.Object
		want string
	}{
		{pyjson.O("os", "windows", "arch", "amd64"), "windows-amd64"},
		{pyjson.O("os", "linux", "arch", "x86_64"), "linux-amd64"},
		{pyjson.O("os", "linux", "arch", "aarch64"), "linux-arm64"},
		{pyjson.O("os", "darwin", "arch", "arm64"), "darwin-arm64"},
		{pyjson.O("os", "Linux", "arch", "X86_64"), "linux-amd64"},
		{pyjson.O("os", "linux", "arch", "riscv64"), ""},
		{pyjson.O("os", "windows"), ""},
		{pyjson.O("arch", "amd64"), ""},
		{nil, ""},
	}
	for _, c := range cases {
		var sy *apiv3.MachineSystem
		if c.sy != nil {
			var decoded apiv3.MachineSystem
			if err := decodeRuntimeJSON(rawBytesOf(c.sy), &decoded); err == nil {
				sy = &decoded
			}
		}
		if seen := TargetOf(sy); seen != c.want {
			t.Errorf("CibleDe : %q, veut %q", seen, c.want)
		}
	}
}

// `odea lancer --modele ""` sends `"model": ""` (the tool's default), not
// nothing (Odea's default) — from argument parsing to the request body.
func TestLaunchEmptyModelIsSent(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var body *pyjson.Object
	g := &Operations{call: v3fake.Call(t, func(m, c string, x any) (any, error) {
		body = asBody(x)
		return v3fake.Spawn(9), nil
	})}
	g.raw = rawOf(g.call)
	base := []string{"lancer", "3", "--poste", "host", "--outil", "zcode", "--depot", "ws", "--role", "r"}
	for _, cases := range []struct {
		name   string
		argv   []string
		sentOk bool
	}{
		{"vide", append(append([]string{}, base...), "--modele", ""), true},
		{"vide avec =", append(append([]string{}, base...), "--modele="), true},
		{"absent", base, false},
	} {
		r, err := gr.Parse(cases.argv)
		if err != nil {
			t.Fatalf("%s : %v", cases.name, err)
		}
		if _, err := g.launch(A(r.Args), nil); err != nil {
			t.Fatalf("%s : %v", cases.name, err)
		}
		if body.Has("model") != cases.sentOk || (cases.sentOk && body.Get("model") != "") {
			t.Errorf("%s : corps %s", cases.name, pyjson.Dumps(body, -1))
		}
	}
}
