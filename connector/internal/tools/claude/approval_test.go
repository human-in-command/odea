package claude

import (
	"errors"
	"odea/connector/internal/testhome"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

// Throwaway HOME and configuration directory: never the real ~/.claude.json, no claude is spawned.

// configBefore: the form Claude Code writes (JSON.stringify, 2 spaces, no final
// newline), with what a naive re-encoding would damage: floats (1e-7,
// 0.00001234), a big integer, escapes, non-ASCII.
const configBefore = `{
  "numStartups": 12,
  "userID": "abc",
  "tipsHistory": {
    "a": 1
  },
  "projects": {
    "/home/x/projects": {
      "allowedTools": [],
      "mcpServers": {},
      "hasTrustDialogAccepted": true,
      "lastCost": 0.00001234,
      "lastAPIDuration": 1e-7,
      "lastSessionId": "é \"q\" \\ \t\u001b"
    },
    "/home/x/projects/refuse": {
      "allowedTools": [],
      "hasTrustDialogAccepted": false,
      "exampleFiles": [
        "a.go"
      ]
    }
  },
  "grand": 123456789012345678901234567890,
  "oauthAccount": {
    "emailAddress": "x@y"
  }
}`

func writeConfig(t *testing.T, contents string) (string, string) {
	t.Helper()
	d := t.TempDir()
	testhome.Set(t, d)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	f := filepath.Join(d, ".claude.json")
	if err := os.WriteFile(f, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return d, f
}

func read(t *testing.T, f string) string {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func leftovers(t *testing.T, d string) []string {
	t.Helper()
	l, _ := filepath.Glob(filepath.Join(d, ".claude.json*"))
	var out []string
	for _, x := range l {
		if filepath.Base(x) != ".claude.json" {
			out = append(out, filepath.Base(x))
		}
	}
	return out
}

func TestApprovalWrittenStaysIdentical(t *testing.T) {
	cfg := configBefore
	refused := "/home/x/projects/refuse"
	if runtime.GOOS == "windows" {
		cfg = strings.ReplaceAll(cfg, "/home/x/projects", "C:/home/x/projects")
		refused = `C:\home\x\projects\refuse`
	}
	d, f := writeConfig(t, cfg)
	folder := filepath.Join(d, "depot")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	key, written, err := ApproveFolder(f, folder+"/")
	wantKey := ProjectKey(folder)
	if err != nil || !written || key != wantKey {
		t.Fatalf("%q %v %v (want %q)", key, written, err, wantKey)
	}
	expected := strings.Replace(cfg, `        "a.go"
      ]
    }
  },`, `        "a.go"
      ]
    },
    "`+wantKey+`": {
      "hasTrustDialogAccepted": true
    }
  },`, 1)
	if got := read(t, f); got != expected {
		t.Errorf("fichier :\n%s\nattendu :\n%s", got, expected)
	}
	if st, _ := os.Stat(f); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("permissions %v", st.Mode().Perm())
	}
	if r := leftovers(t, d); len(r) != 0 {
		t.Errorf("restes (temporaire ou verrou) : %v", r)
	}
	if !IsApproved(folder, Projects(f)) {
		t.Error("relu : pas approuvé")
	}

	before := read(t, f)
	if _, written, err := ApproveFolder(f, refused); err != nil || !written {
		t.Fatalf("%v %v", written, err)
	}
	if got, want := read(t, f), strings.Replace(before, `"hasTrustDialogAccepted": false`, `"hasTrustDialogAccepted": true`, 1); got != want {
		t.Errorf("entrée à false :\n%s", got)
	}
}

func TestApprovalAlreadyDoneNotRewritten(t *testing.T) {
	cfg := configBefore
	already := "/home/x/projects"
	if runtime.GOOS == "windows" {
		cfg = strings.ReplaceAll(cfg, "/home/x/projects", "C:/home/x/projects")
		already = `C:\home\x\projects`
	}
	_, f := writeConfig(t, cfg)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
	bf, _ := os.Stat(f)
	wantKey := ProjectKey(already)
	key, written, err := ApproveFolder(f, already)
	if err != nil || written || key != wantKey {
		t.Fatalf("%q %v %v", key, written, err)
	}
	ap, _ := os.Stat(f)
	if !ap.ModTime().Equal(bf.ModTime()) || !os.SameFile(bf, ap) || read(t, f) != cfg {
		t.Error("fichier déjà approuvé réécrit")
	}
}

// The guard compares the CONTENT, not the bytes: the same content in another form (4-space
// indentation) is approved, and rewritten in Claude Code's format.
func TestApprovalOtherIndentationAccepted(t *testing.T) {
	four := strings.ReplaceAll(configBefore, "  ", "    ")
	d, f := writeConfig(t, four)
	folder := filepath.Join(d, "z")
	if _, written, err := ApproveFolder(f, folder); err != nil || !written {
		t.Fatalf("contenu équivalent refusé : %v %v", written, err)
	}
	expected := strings.Replace(configBefore, `        "a.go"
      ]
    }
  },`, `        "a.go"
      ]
    },
    "`+ProjectKey(folder)+`": {
      "hasTrustDialogAccepted": true
    }
  },`, 1)
	if got := read(t, f); got != expected {
		t.Errorf("fichier :\n%s", got)
	}
	if r := leftovers(t, d); len(r) != 0 {
		t.Errorf("restes : %v", r)
	}
}

func TestApprovalEscapedAccents(t *testing.T) {
	escaped := `{
  "numStartups": 3,
  "projects": {
    "/home/x/café": {
      "hasTrustDialogAccepted": true,
      "note": "été 😀 \u0001 à",
      "lastCost": 1.0
    }
  },
  "grand": 123456789012345678901234567890
}`
	d, f := writeConfig(t, escaped)
	folder := filepath.Join(d, "dépôt")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, written, err := ApproveFolder(f, folder); err != nil || !written {
		t.Fatalf("accents échappés refusés : %v %v", written, err)
	}
	expected := `{
  "numStartups": 3,
  "projects": {
    "/home/x/café": {
      "hasTrustDialogAccepted": true,
      "note": "été 😀 \u0001 à",
      "lastCost": 1.0
    },
    "` + ProjectKey(folder) + `": {
      "hasTrustDialogAccepted": true
    }
  },
  "grand": 123456789012345678901234567890
}`
	if got := read(t, f); got != expected {
		t.Errorf("fichier :\n%s\nattendu :\n%s", got, expected)
	}
	if st, _ := os.Stat(f); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("permissions %v", st.Mode().Perm())
	}
	if r := leftovers(t, d); len(r) != 0 {
		t.Errorf("restes : %v", r)
	}
	if !IsApproved(folder, Projects(f)) {
		t.Error("relu : pas approuvé")
	}
	before := read(t, f)
	if _, written, err := ApproveFolder(f, folder); err != nil || written || read(t, f) != before {
		t.Errorf("deuxième appel : %v %v", written, err)
	}
}

func TestApprovalRefusedLossyOrUnreadable(t *testing.T) {
	cases := map[string]string{
		"tableau":              `[1, 2]`,
		"illisible":            `{"projects": {`,
		"vide":                 ``,
		"deux valeurs":         `{} {}`,
		"projects pas objet":   `{"projects": [1]}`,
		"entrée pas objet":     `{"projects": {"@DOSSIER@": 3}}`,
		"substitut seul":       `{"a": "\ud83d", "projects": {}}`,
		"substitut bas seul":   `{"a": "\ude00", "projects": {}}`,
		"substitut haut + a":   `{"a": "\ud83dx", "projects": {}}`,
		"UTF-8 invalide":       "{\"a\": \"\xff\", \"projects\": {}}",
		"clé à substitut seul": `{"\ud83d": 1, "projects": {}}`,
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			d, f := writeConfig(t, "")
			folder := filepath.Join(d, "z")
			contents = strings.ReplaceAll(contents, "@DOSSIER@", folder)
			if err := os.WriteFile(f, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, written, err := ApproveFolder(f, folder); err == nil || written {
				t.Fatalf("écrit malgré un contenu refusable : %v %v", written, err)
			}
			if read(t, f) != contents || len(leftovers(t, d)) != 0 {
				t.Error("fichier touché")
			}
		})
	}
}

// The content comparison itself: exact on numbers (text as read), key order and
// types.
func TestSameContents(t *testing.T) {
	load := func(s string) any {
		v, err := parseOrderedJSON([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	equalOnes := [][2]string{
		{`{"a": [1, {"b": null}], "c": "é"}`, `{"a":[1,{"b":null}],"c":"é"}`},
		{`{}`, "{ \n}"},
	}
	for _, p := range equalOnes {
		if !sameOrderedContents(load(p[0]), load(p[1])) {
			t.Errorf("devraient être égaux : %s / %s", p[0], p[1])
		}
	}
	different := [][2]string{
		{`{"a": 1}`, `{"a": 1.0}`},
		{`{"a": 1}`, `{"a": true}`},
		{`{"a": 1, "b": 2}`, `{"b": 2, "a": 1}`},
		{`{"a": 1}`, `{"a": 1, "b": 2}`},
		{`{"a": [1, 2]}`, `{"a": [2, 1]}`},
		{`{"a": "x"}`, `{"a": "y"}`},
		{`{"a": null}`, `{"a": 0}`},
		{`{"a": {}}`, `{"a": []}`},
	}
	for _, p := range different {
		if sameOrderedContents(load(p[0]), load(p[1])) {
			t.Errorf("devraient différer : %s / %s", p[0], p[1])
		}
	}
}

func TestConfigFile(t *testing.T) {
	d := t.TempDir()
	home := filepath.Join(d, "home")
	conf := filepath.Join(d, "conf")
	_ = os.MkdirAll(conf, 0o755)
	env := []string{"HOME=" + home, "USERPROFILE=" + home}
	if got := ConfigFile(env); got != filepath.Join(home, ".claude.json") {
		t.Errorf("défaut : %s", got)
	}
	env = append(env, "CLAUDE_CONFIG_DIR="+conf)
	if got := ConfigFile(env); got != filepath.Join(conf, ".claude.json") {
		t.Errorf("CLAUDE_CONFIG_DIR : %s", got)
	}
	_ = os.WriteFile(filepath.Join(conf, ".config.json"), []byte("{}"), 0o600)
	if got := ConfigFile(env); got != filepath.Join(conf, ".config.json") {
		t.Errorf("ancien emplacement : %s", got)
	}
}

func newLauncher(t *testing.T) *Claude {
	t.Helper()
	c := trialCheckedRepo(&Claude{machine: &simulatedMachine{liveOnes: map[int]bool{}}, root: t.TempDir(), stateDir: t.TempDir(),
		readings: map[string]*reading{}, launchedList: map[string]*launchedConversation{}})
	t.Cleanup(c.stopWatches)
	return c
}

func trialCheckedRepo(c *Claude) *Claude {
	c.gitRoot = func(d string) string { return d }
	c.checked = func(string) bool { return true }
	return c
}

func noApprovalPause(t *testing.T) {
	t.Helper()
	prevPause := pause
	pause = func(time.Duration) {}
	t.Cleanup(func() { pause = prevPause })
}

func launching(folder string) contract.Launch {
	return contract.Launch{Folder: folder, Name: "n", Instruction: "Accueil", Permission: "bypassPermissions",
		Binary: "/nulle/part/claude"}
}

// The approval is written before `claude --bg`: a missing binary then fails with the approval
// already set.
func TestLaunchApprovesFirst(t *testing.T) {
	d, f := writeConfig(t, configBefore)
	folder := filepath.Join(d, "depot")
	_ = os.Mkdir(folder, 0o755)
	var journal []string
	var pauses []time.Duration
	before := pause
	pause = func(d time.Duration) { pauses = append(pauses, d) }
	defer func() { pause = before }()
	c := newLauncher(t)
	c.Journal = func(s string) { journal = append(journal, s) }
	_, err := c.Launch(launching(folder))
	if err == nil || !strings.Contains(err.Error(), "FileNotFoundError") {
		t.Fatalf("attendu l'échec du binaire absent, après l'approbation : %v", err)
	}
	if !IsApproved(folder, Projects(f)) {
		t.Error("pas approuvé avant le lancement")
	}
	if len(journal) != 1 || !strings.Contains(journal[0], "folder approved for Claude Code: "+ProjectKey(folder)) {
		t.Errorf("journal : %v", journal)
	}
	if len(pauses) != 1 || pauses[0] != trustRereadDelay {
		t.Errorf("pause après l'écriture : %v", pauses)
	}
	if got, err := c.approveForLaunch(folder, os.Environ()); err != nil || got != "" {
		t.Errorf("déjà approuvé : %q %v", got, err)
	}
	if len(pauses) != 1 {
		t.Errorf("déjà approuvé : pas de pause attendue, %v", pauses)
	}
}

func TestLaunchWriteFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("dossier en lecture seule : Unix, non root")
	}
	d, f := writeConfig(t, configBefore)
	folder := filepath.Join(d, "depot")
	_ = os.Mkdir(folder, 0o755)
	if err := os.Chmod(d, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(d, 0o700)
	_, err := newLauncher(t).Launch(launching(folder))
	var e *contract.Failure
	if err == nil || !errors.As(err, &e) || !strings.Contains(err.Error(), "cannot approve folder for Claude Code") ||
		strings.Contains(err.Error(), "FileNotFoundError") {
		t.Fatalf("attendu l'échec de l'approbation avant le binaire : %v", err)
	}
	if read(t, f) != configBefore {
		t.Error("fichier modifié")
	}
	_ = os.Chmod(d, 0o700)
	_ = os.Remove(f)
	if _, err := newLauncher(t).Launch(launching(folder)); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("fichier absent : %v", err)
	}
	if _, e := os.Stat(f); e == nil {
		t.Error("fichier créé")
	}
}
