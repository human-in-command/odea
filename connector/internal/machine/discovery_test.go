//go:build !windows

package machine

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

// Expected values recorded once from the Python implementation: the names must stay identical.

func TestNameLikePython(t *testing.T) {
	got := Name([]string{"/a/x", "/b/x", "/c/b/x", "/d/.cache", "/e/é té", "/f/-x-", "/"}, map[string]bool{"x-2": true})
	want := []Pair{{"x", "/a/x"}, {"b-x", "/b/x"}, {"x-3", "/c/b/x"}, {"cache", "/d/.cache"}, {"t", "/e/é té"},
		{"f-x", "/f/-x-"}, {"root", "/"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d : %v, attendu %v", i, got[i], want[i])
		}
	}
}

func TestFnmatchLikePython(t *testing.T) {
	cases := []struct {
		name, pattern string
		ok            bool
	}{{"node_modules", "node_*", true}, {"a.b", "*.b", true}, {"ab", "a?", true}, {"x", "[!a]", true},
		{"a", "[!a]", false}, {"b", "[ab]", true}, {"[", "[", true}, {`a\b`, `a\b`, true}, {"abc", "a", false}}
	for _, c := range cases {
		if Fnmatch(c.name, c.pattern) != c.ok {
			t.Errorf("%q %q", c.name, c.pattern)
		}
	}
}

func TestRealPathAndDiscovery(t *testing.T) {
	d := RealPath(t.TempDir())
	for _, p := range []string{"projets/a/.git", "projets/b/sous", "projets/node_modules/c/.git", "projets/.cache/d/.git",
		"projets/b/sous/e/.git", "loin/f/.git"} {
		if err := os.MkdirAll(filepath.Join(d, p), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(d, "projets/wt"), 0o700)
	os.WriteFile(filepath.Join(d, "projets/wt/.git"), []byte("gitdir: x"), 0o600)
	if err := os.Symlink(filepath.Join(d, "loin"), filepath.Join(d, "projets/lien")); err != nil {
		t.Fatal(err)
	} else if got := RealPath(filepath.Join(d, "projets/lien/f")); got != filepath.Join(d, "loin/f") {
		t.Errorf("lien : %s", got)
	}
	if got := RealPath(filepath.Join(d, "projets/absent/../a/x")); got != filepath.Join(d, "projets/a/x") {
		t.Errorf("non strict : %s", got)
	}
	conf, err := config.DecodeConfig([]byte(`{"decouverte": {"racines": ["` + filepath.Join(d, "projets") + `", "/n/existe/pas"], "profondeur": "3"}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := DiscoveryConf(conf)
	if r == nil || len(r.Roots) != 1 || r.Depth != 3 || r.DefaultRoots || r.EveryS != 60 || !r.Sessions {
		t.Fatalf("%+v", r)
	}
	repos := FindRepositories(r, nil)
	want := []string{filepath.Join(d, "projets/a"), filepath.Join(d, "projets/b/sous/e")}
	if len(repos) != 2 || repos[0] != want[0] || repos[1] != want[1] {
		t.Errorf("dépôts : %v", repos)
	}
	if GitNature(filepath.Join(d, "projets/wt")) != "worktree" {
		t.Error("worktree")
	}
	if _, ok := AllowedPath(filepath.Join(d, "projets/lien/f"), r); ok {
		t.Error("un lien qui sort des racines n'est pas permis")
	}
	if _, ok := AllowedPath(filepath.Join(d, "projets/node_modules/c"), r); ok {
		t.Error("un dossier exclu n'est pas permis")
	}
	if p, ok := AllowedPath(filepath.Join(d, "projets/b/../a"), r); !ok || p != filepath.Join(d, "projets/a") {
		t.Errorf("%s %v", p, ok)
	}
	lines := Discover(r, []string{filepath.Join(d, "projets/b/sous/e/x"), filepath.Join(d, "loin/f")},
		[]Pair{{"conf", filepath.Join(d, "projets/a")}}, nil, nil)
	if len(lines) != 3 || lines[0].Source != "configuration" || lines[1].Name != "f" || lines[1].Source != "session" ||
		lines[2].Name != "e" || lines[2].Source != "root" {
		t.Errorf("%+v", lines)
	}
	l, err := ListDir(filepath.Join(d, "projets"), r, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if n := len(l.Entries); n != 3 {
		t.Errorf("%d entrées : %+v", n, l)
	}
	if _, err := ListDir("/etc", r, nil); err == nil {
		t.Error("hors racines : refus attendu")
	}
	if cfg := mustDecodeConfig(t, `{"decouverte": false}`); DiscoveryConf(cfg) != nil {
		t.Error("decouverte false")
	}
}

func TestDiscoverConfirmedDeeperReposAndPlainFolders(t *testing.T) {
	if Depth != 4 {
		t.Fatalf("Depth = %d, want 4", Depth)
	}
	d := RealPath(t.TempDir())
	root := filepath.Join(d, "projets")
	shallowRepo := filepath.Join(root, "alpha")
	deepRepo := filepath.Join(root, "d1", "d2", "d3", "d4", "alpha")
	deepPlain := filepath.Join(root, "d1", "d2", "d3", "d4", "notes")
	cfgRepo := filepath.Join(d, "other", "cfg-repo")
	missingPath := filepath.Join(root, "d1", "d2", "d3", "d4", "missing")
	for _, p := range []string{
		filepath.Join(shallowRepo, ".git"),
		filepath.Join(deepRepo, ".git"),
		deepPlain,
		filepath.Join(cfgRepo, ".git"),
	} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	r := &contract.Rules{Roots: []string{root}, Depth: Depth, Sessions: false}
	if found := FindRepositories(r, nil); len(found) != 1 || found[0] != shallowRepo {
		t.Fatalf("expected only shallowRepo from depth scan, got %v", found)
	}
	lines := Discover(
		r,
		nil,
		[]Pair{{"cfg", cfgRepo}},
		[]string{cfgRepo, deepRepo, deepPlain, missingPath},
		nil,
	)
	if len(lines) != 4 {
		t.Fatalf("expected 4 rows, got %+v", lines)
	}
	if lines[0] != (Row{Name: "cfg", Path: cfgRepo, Source: "configuration"}) {
		t.Errorf("row 0: %+v", lines[0])
	}
	if lines[1].Source != "confirmed" || lines[1].Path != deepRepo || lines[1].Name != "alpha" {
		t.Errorf("row 1: %+v", lines[1])
	}
	if lines[2].Source != "confirmed" || lines[2].Path != deepPlain || lines[2].Name != "notes" {
		t.Errorf("row 2: %+v", lines[2])
	}
	if lines[3].Source != "root" || lines[3].Path != shallowRepo || lines[3].Name != "projets-alpha" {
		t.Errorf("row 3: %+v", lines[3])
	}
}

func mustDecodeConfig(t *testing.T, s string) *config.MachineConfig {
	t.Helper()
	cfg, err := config.DecodeConfig([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestExclusiveLock(t *testing.T) {
	m := LocalePath()
	p := filepath.Join(t.TempDir(), "x", "v.lock")
	v1, err := m.Lock(p)
	if err != nil || v1 == nil {
		t.Fatalf("%v %v", v1, err)
	}
	if !LockHeld(p) {
		t.Error("sonde : tenu")
	}
	if v2, err := m.Lock(p); v2 != nil || err != nil {
		t.Errorf("second détenteur : %v %v", v2, err)
	}
	v1.Release()
	if LockHeld(p) {
		t.Error("sonde : libre")
	}
	if v3, _ := m.Lock(p); v3 == nil {
		t.Error("repris après libération")
	}
	var _ contract.Lock = v1
}

func TestDiscoveryConfExcludesDriveRoot(t *testing.T) {
	dir := RealPath(t.TempDir())
	t.Chdir(dir)
	realDir := filepath.Join(dir, "projects")
	for _, entry := range []string{realDir, filepath.Join(dir, `C:\`), filepath.Join(dir, "C:")} {
		if err := os.MkdirAll(entry, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	conf := &config.MachineConfig{
		Discovery: &config.DiscoveryConfig{
			Roots: []string{`C:\`, `C:/`, realDir},
		},
	}
	rules := DiscoveryConf(conf)
	if rules == nil || len(rules.Roots) != 1 || rules.Roots[0] != realDir {
		t.Fatalf("expected only %q, got %+v", realDir, rules)
	}
}
