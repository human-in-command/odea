package main

import (
	"encoding/json"
	"odea/connector/internal/testhome"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/version"
)

// Witnesses recorded in Python: bytes.decode("utf-8", "replace").
func TestDecodeReplaceLikePython(t *testing.T) {
	for raw, expected := range map[string]string{
		"été":           "été",
		"a\xffb":        "a�b",
		"\xe2\x82A":     "�A",
		"\xff\xfe":      "��",
		"\xed\xa0\x80":  "���",
		"\xf0\x9f\x98":  "�",
		"\xc3":          "�",
		"x\xf4\x90\x80": "x���",
	} {
		if r := decodeReplace([]byte(raw)); r != expected {
			t.Errorf("%q → %q, attendu %q", raw, r, expected)
		}
	}
}

// An exceeded limit is refused by the command itself, before any connection
// — without a machine (nil), a send would panic.
func TestLimitRefusedBeforeSend(t *testing.T) {
	var output, errs strings.Builder
	code := command(nil, []string{"decide", "35", strings.Repeat("d", 501)}, nil, &output, &errs)
	if code != grammar.USAGE {
		t.Fatalf("code %d, output %q", code, output.String())
	}
	if output.String() != "usage: <text>: 500 characters at most (got 501) → odea help decide\n" {
		t.Errorf("output %q", output.String())
	}
}

// The command's paths are those of its current folder (the connector runs
// elsewhere) — `--vers` of `piece`, the file of `joindre`.
func TestCommandPaths(t *testing.T) {
	args := grammar.Args{"thread": grammar.Int64(88), "path": grammar.Str("docs/rapport.docx")}
	commandPaths("attach", args, "/home/x/depot")
	if args.String("path") != "/home/x/depot/docs/rapport.docx" {
		t.Errorf("joindre : %v", args["path"])
	}
	args = grammar.Args{"path": grammar.Str("/tmp/a.png")}
	commandPaths("attach", args, "/home/x/depot")
	if args.String("path") != "/tmp/a.png" {
		t.Errorf("absolu : %v", args["path"])
	}
	args = grammar.Args{"file": grammar.Str("maquettes/a.png")}
	commandPaths("block", args, "/home/x/depot")
	if args.String("file") != "/home/x/depot/maquettes/a.png" {
		t.Errorf("bloc --fichier : %v", args["file"])
	}
	args = grammar.Args{"to": grammar.Str("pieces/")}
	commandPaths("attachment", args, "/home/x/depot")
	if args.String("to") != "/home/x/depot/pieces/" {
		t.Errorf("piece : %v", args["to"])
	}
	args = grammar.Args{"path": grammar.Str("a.png")}
	commandPaths("write", args, "/home/x/depot")
	if args.String("path") != "a.png" {
		t.Errorf("autre commande touchée : %v", args["path"])
	}
}

// On Windows, the help of a command that takes text shows the --file form
// (PowerShell 5.1 loses accents in a pipe); elsewhere, nothing.
func TestWindowsHelpAddendum(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	c := helpAddendum("windows", g.Command("request"))
	if !strings.Contains(c, "\nSet-Content -Encoding UTF8 -Path $env:TEMP\\odea-<code>.txt -Value @'\n") ||
		!strings.Contains(c, "\n'@\nodea request … --file $env:TEMP\\odea-<code>.txt\n") {
		t.Errorf("request: %q", c)
	}
	if c := helpAddendum("windows", g.Command("write")); !strings.Contains(c, "\nodea write … --text-file $env:TEMP\\odea-<code>.txt\n") {
		t.Errorf("write: %q", c)
	}
	if !strings.Contains(helpAddendum("windows", nil), "--file <path>") {
		t.Error("the list of commands: no reminder")
	}
	for _, x := range []struct{ goos, name string }{{"linux", "request"}, {"darwin", "request"}, {"windows", "block"}, {"windows", "doc"}, {"windows", "read"}} {
		if c := helpAddendum(x.goos, g.Command(x.name)); c != "" {
			t.Errorf("%s %s: %q", x.goos, x.name, c)
		}
	}
}

// `odea help install` (and the other system subcommands) answers without
// going through the service — it would be "unknown command", although
// `install` appears in `odea help`.
func TestSystemHelp(t *testing.T) {
	for _, c := range []string{"install", "enroll", "uninstall", "update", "off", "on", "state", "version", "connector", "shim", "wait"} {
		var output, errs strings.Builder
		code := launch(nil, []string{"help", c}, nil, &output, &errs)
		if code != grammar.OK || !strings.Contains(output.String(), "odea "+c) {
			t.Errorf("help %s: %d %q", c, code, output.String())
		}
	}
	var output strings.Builder
	launch(nil, []string{"help", "install"}, nil, &output, &output)
	for _, pattern := range []string{"https://odea.example.com", "tools.<tool>.binary", "former Odea installation", "\"Reconnect\" on that machine's card"} {
		if !strings.Contains(output.String(), pattern) {
			t.Errorf("help install: %q missing", pattern)
		}
	}
}

// The options of the system subcommands only accept their English names;
// former French names are rejected.
func TestSystemOptions(t *testing.T) {
	type known struct{ values, flags []string }
	install := known{[]string{"code", "account", "url", "machine"}, []string{"text", "yes", "review"}}
	update := known{[]string{"url"}, []string{"check", "force", "after-shutdown"}}
	for _, c := range []struct {
		argv                  []string
		known                 known
		wantValue, wantOption string
	}{
		{[]string{"--account", "ID"}, install, "account", ""},
		{[]string{"--account=ID"}, install, "account", ""},
		{[]string{"--text"}, install, "", "text"},
		{[]string{"--yes"}, install, "", "yes"},
		{[]string{"--review"}, install, "", "review"},
		{[]string{"--replace"}, known{install.values, []string{"replace"}}, "", "replace"},
		{[]string{"--all"}, known{nil, []string{"all"}}, "", "all"},
		{[]string{"--check"}, update, "", "check"},
		{[]string{"--force"}, update, "", "force"},
		{[]string{"--after-shutdown"}, update, "", "after-shutdown"},
	} {
		v, d, err := lineOptions(c.argv, c.known.values, c.known.flags)
		if err != nil {
			t.Errorf("%q: %v", c.argv, err)
			continue
		}
		if len(v)+len(d) != 1 {
			t.Errorf("%q: %v %v (one option expected)", c.argv, v, d)
			continue
		}
		if c.wantValue != "" && v[c.wantValue] != "ID" {
			t.Errorf("%q: %v", c.argv, v)
		}
		if c.wantOption != "" && !d[c.wantOption] {
			t.Errorf("%q: %v", c.argv, d)
		}
	}
	for _, c := range []struct {
		argv  []string
		known known
	}{
		{[]string{"--compte", "ID"}, install},
		{[]string{"--texte"}, install},
		{[]string{"--oui"}, install},
		{[]string{"--revoir"}, install},
		{[]string{"--remplacer"}, known{install.values, []string{"replace"}}},
		{[]string{"--tout"}, known{nil, []string{"all"}}},
		{[]string{"--verifier"}, update},
		{[]string{"--forcer"}, update},
	} {
		if _, _, err := lineOptions(c.argv, c.known.values, c.known.flags); err == nil {
			t.Errorf("former French option %q unexpectedly accepted", c.argv)
		}
	}
	// `update --apres-arret` / `mettre-a-jour --apres-arret` stays accepted for
	// the systemd `ExecStopPost` self-update rollback contract.
	testhome.Set(t, t.TempDir())
	for _, cmd := range []string{"update", "mettre-a-jour"} {
		var output strings.Builder
		if code := launch(nil, []string{cmd, "--apres-arret"}, nil, &output, &output); code != grammar.OK {
			t.Errorf("%s --apres-arret: exit %d, output %q", cmd, code, output.String())
		}
	}
	// `version` keeps accepting `--verifier` for self-update compatibility with older binaries.
	for _, name := range []string{"--number", "--verifier"} {
		var output strings.Builder
		if code := launch(nil, []string{"version", name}, nil, &output, &output); code != grammar.OK || output.String() != version.Version+"\n" {
			t.Errorf("version %s: %d %q", name, code, output.String())
		}
	}
	en := readOptions([]string{"--once", "--detect", "--measure-local", "--with-agora"})
	if !en.one || !en.detect || !en.measureLocal || !en.withAgora || en.unknownOne != "" {
		t.Errorf("connector options: %+v", en)
	}
	for _, former := range []string{"--une-fois", "--detecter", "--mesurer-local", "--avec-agora"} {
		got := readOptions([]string{former})
		if got.one || got.detect || got.measureLocal || got.withAgora || got.unknownOne != former {
			t.Errorf("former connector option %s unexpectedly accepted: %+v", former, got)
		}
	}
}

// `--version` and `-v` are aliases for `version` and print the exact same line.
func TestVersionFlags(t *testing.T) {
	want := version.Text() + "\n"
	for _, flag := range []string{"version", "--version", "-v"} {
		var out, errs strings.Builder
		code := launch(nil, []string{flag}, nil, &out, &errs)
		if code != grammar.OK {
			t.Errorf("%s: exit code %d, want %d", flag, code, grammar.OK)
		}
		if out.String() != want {
			t.Errorf("%s: output %q, want %q", flag, out.String(), want)
		}
		if errs.Len() != 0 {
			t.Errorf("%s: unexpected stderr %q", flag, errs.String())
		}
	}
}

func TestPingAndCommandQueryWireFormat(t *testing.T) {
	pingRaw, err := json.Marshal(pingQuery{V: 2, Command: "ping"})
	if err != nil {
		t.Fatal(err)
	}
	if string(pingRaw) != `{"v":2,"command":"ping"}` {
		t.Fatalf("pingQuery JSON = %s", pingRaw)
	}

	bodyText := "hello"
	sessionName := "abc"
	withTmp := commandQuery{
		V:       2,
		Command: "file",
		Args:    grammar.Args{"thread": grammar.Int64(5), "to": grammar.Str("/tmp/out")},
		Body:    &bodyText,
		JSON:    true,
		Session: &sessionName,
		Hints:   map[string]string{"ODEA_SESSION_ID": "5"},
		French:  []string{"fichier"},
		Tmp:     "/tmp",
	}
	withTmpRaw, err := json.Marshal(withTmp)
	if err != nil {
		t.Fatal(err)
	}
	wantWithTmp := `{"v":2,"command":"file","args":{"thread":5,"to":"/tmp/out"},"body":"hello","json":true,"session":"abc","hints":{"ODEA_SESSION_ID":"5"},"french":["fichier"],"tmp":"/tmp"}`
	if string(withTmpRaw) != wantWithTmp {
		t.Fatalf("commandQuery with tmp = %s, want %s", withTmpRaw, wantWithTmp)
	}

	withoutTmp := commandQuery{
		V:       2,
		Command: "read",
		Args:    grammar.Args{"thread": grammar.Int64(5)},
		Hints:   map[string]string{},
	}
	withoutTmpRaw, err := json.Marshal(withoutTmp)
	if err != nil {
		t.Fatal(err)
	}
	wantWithoutTmp := `{"v":2,"command":"read","args":{"thread":5},"body":null,"json":false,"session":null,"hints":{},"french":null}`
	if string(withoutTmpRaw) != wantWithoutTmp {
		t.Fatalf("commandQuery without tmp = %s, want %s", withoutTmpRaw, wantWithoutTmp)
	}
}

func TestSessionHintsIncludesSessionProof(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ODEA_SESSION_ID", "61")
	t.Setenv("ODEA_SESSION_PROOF", "proof-abc_123-XYZ")
	hints := sessionHints(g)
	if hints["ODEA_SESSION_ID"] != "61" || hints["ODEA_SESSION_PROOF"] != "proof-abc_123-XYZ" {
		t.Fatalf("sessionHints = %v", hints)
	}
}
