package machine

// Repository discovery on Windows, on a fake disk (no access to the real
// disk, no git): compiled and tested everywhere.

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

const testProfile = `C:\Users\emma`

func TestWindowsPathThreeSpellings(t *testing.T) {
	for _, p := range []string{`C:\Sources\acme\coher`, `C:/Sources/acme/coher`, `/c/Sources/acme/coher`,
		`/c:/Sources/acme/coher`, `c:\Sources\acme\coher\`, `C:\Sources\\acme\.\coher`} {
		if c := WindowsPath(p); c != `C:\Sources\acme\coher` {
			t.Errorf("%q : %q", p, c)
		}
	}
	if WindowsKey(`C:\sources\ACME\Coher`) != WindowsKey(`/c/Sources/acme/coher`) {
		t.Error("la clé tient compte de la casse")
	}
	if WindowsPath(`C:\Sources\Agregio\Scale Vpp\dispatch`) != `C:\Sources\Agregio\Scale Vpp\dispatch` {
		t.Error("l'écriture d'origine (casse, espaces) n'est pas gardée")
	}
	for p, expected := range map[string]string{`C:\`: `C:\`, `c:/`: `C:\`, `/d`: `D:\`, `/e/`: `E:\`, `C:`: ""} {
		if c := WindowsPath(p); c != expected {
			t.Errorf("%q : %q, attendu %q", p, c, expected)
		}
	}
	for _, p := range []string{"", "relatif", `relatif\a`, `C:relatif`, `\\serveur\partage`, `//serveur/partage`,
		`\\?\C:\a`, `/home/emma`, `/cc/x`, `C:\a\..\b`, "C:\\a\x00b", `1:\a`} {
		if c := WindowsPath(p); c != "" {
			t.Errorf("%q accepté : %q", p, c)
		}
	}
}

func TestUnderWindowsRoot(t *testing.T) {
	roots := []string{testProfile, `C:\Sources`, `D:\`}
	for path, expected := range map[string]string{
		`C:\Sources\acme\coher`: `C:\Sources`, `c:/sources`: `C:\Sources`, `C:\Users\Emma\x`: testProfile,
		`D:\a\b`: `D:\`, `C:\Sources2\x`: "", `E:\Sources`: "", `C:\Users`: ""} {
		r, ok := UnderWindowsRoot(path, roots)
		if r != expected || ok != (expected != "") {
			t.Errorf("%q : %q %v, attendu %q", path, r, ok, expected)
		}
	}
}

func testRules() *contract.Rules {
	return WindowsDiscoveryConf(&config.MachineConfig{}, testEnv(nil))
}

func testEnv(exists map[string]bool) WindowsEnv {
	return WindowsEnv{
		Profile: testProfile,
		Drive:   "C:",
		Exists: func(p string) bool {
			if exists == nil {
				return true
			}
			return exists[WindowsKey(p)]
		},
		Cloud: func(p string) bool { return strings.HasPrefix(WindowsKey(p), `g:`) },
		Env: func(n string) string {
			if n == "OneDrive" {
				return testProfile + `\OneDrive`
			}
			return ""
		},
	}
}

func TestIsExcludedWindows(t *testing.T) {
	r := testRules()
	for path, expected := range map[string]bool{
		testProfile + `\AppData`: true, testProfile + `\Node_Modules`: true, testProfile + `\.cache`: true,
		testProfile + `\Scoop\apps`: true, testProfile + `\scoop`: true, testProfile + `\.cargo`: true,
		testProfile + `\go\pkg\mod`: true, testProfile + `\OneDrive\x`: true, testProfile + `\OneDrive - Acme`: true,
		`C:\Sources\$RECYCLE.BIN`: true, `D:\System Volume Information`: true, `C:\Sources\a\.venv`: true,
		testProfile + `\Desktop`: false, testProfile + `\go\src`: false, `C:\Sources\acme\knowledge base`: false,
		testProfile + `\scoopy`: false} {
		if IsExcludedWindows(path, r, r.Hidden, testProfile) != expected {
			t.Errorf("%q : attendu %v", path, expected)
		}
	}
}

func TestWindowsDiscoveryConfDefaults(t *testing.T) {
	r := testRules()
	if !reflect.DeepEqual(r.Roots, []string{testProfile, `C:\Sources`}) || !r.DefaultRoots {
		t.Fatalf("racines : %v", r.Roots)
	}
	if r.Depth != WindowsDepth || r.Sessions || r.EveryS != DiscoveryS {
		t.Errorf("profondeur %d, sessions %v, période %v", r.Depth, r.Sessions, r.EveryS)
	}
	if !contract.Contains(r.Exclusions, testProfile+`\OneDrive`) || !contract.Contains(r.Exclusions, "node_modules") {
		t.Errorf("exclusions : %v", r.Exclusions)
	}
	// C:\Sources missing: the profile alone.
	r = WindowsDiscoveryConf(&config.MachineConfig{}, testEnv(map[string]bool{WindowsKey(testProfile): true}))
	if !reflect.DeepEqual(r.Roots, []string{testProfile}) {
		t.Errorf("sans C:\\Sources : %v", r.Roots)
	}
	if WindowsDiscoveryConf(&config.MachineConfig{Discovery: &config.DiscoveryConfig{Disabled: true}}, testEnv(nil)) != nil {
		t.Error(`"decouverte": false`)
	}
}

func TestWindowsDiscoveryConfExtraRoots(t *testing.T) {
	conf, err := config.DecodeConfig([]byte(`{"decouverte":{"racines":["D:\\","E:/","G:\\","c:\\sources","relatif","~\\Projets"],"profondeur":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := WindowsDiscoveryConf(conf, testEnv(nil))
	expected := []string{testProfile, `C:\Sources`, `D:\`, `E:\`, testProfile + `\Projets`}
	if !reflect.DeepEqual(r.Roots, expected) || r.DefaultRoots || r.Depth != 3 {
		t.Errorf("racines %v (défaut %v), profondeur %d", r.Roots, r.DefaultRoots, r.Depth)
	}
}

// fakeDisk: Windows paths; `.git/`: a .git folder, `.git`: a file
// (worktree), `@` at the end: a reparse point (junction, link).
type fakeDisk struct {
	entries map[string][]WindowsEntry
	git     map[string][2]string
	calls   []string
}

func newDisk(paths ...string) *fakeDisk {
	d := &fakeDisk{entries: map[string][]WindowsEntry{}, git: map[string][2]string{}}
	seenSet := map[string]bool{}
	for _, c := range paths {
		reparse := strings.HasSuffix(c, "@")
		c = strings.TrimSuffix(c, "@")
		file := strings.HasSuffix(c, `\.git`)
		c = strings.TrimSuffix(c, `\`)
		parts := strings.Split(c, `\`)
		for i := 1; i < len(parts); i++ {
			parent, name := strings.Join(parts[:i], `\`), parts[i]
			if i == 1 {
				parent += `\`
			}
			key := WindowsKey(parent) + "|" + strings.ToLower(name)
			if seenSet[key] {
				continue
			}
			seenSet[key] = true
			last := i == len(parts)-1
			e := WindowsEntry{Name: name, Folder: !(last && file), Reparse: last && reparse}
			d.entries[WindowsKey(parent)] = append(d.entries[WindowsKey(parent)], e)
		}
	}
	return d
}

func (d *fakeDisk) disk() WindowsDisk {
	return WindowsDisk{
		Read: func(p string) ([]WindowsEntry, error) {
			e, ok := d.entries[WindowsKey(p)]
			if !ok {
				return nil, errors.New("absent")
			}
			return e, nil
		},
		Git: func(p string) (string, string, error) {
			d.calls = append(d.calls, p)
			g, ok := d.git[WindowsKey(p)]
			if !ok {
				return "", "", errors.New("fatal: not a git repository")
			}
			return g[0], g[1], nil
		},
	}
}

func (d *fakeDisk) repo(path string) {
	d.git[WindowsKey(path)] = [2]string{strings.ReplaceAll(path, `\`, "/"), ".git"}
}

func demo() *fakeDisk {
	d := newDisk(
		testProfile+`\demo-control\.git\`,
		testProfile+`\Desktop\Travel Planificator\common\flights-mcp-server\.git\`,
		testProfile+`\AppData\Local\x\.git\`,
		testProfile+`\scoop\buckets\main\.git\`,
		testProfile+`\OneDrive\proj\.git\`,
		testProfile+`\Lien@`,
		testProfile+`\.cache\y\.git\`,
		testProfile+`\node_modules\z\.git\`,
		`C:\Sources\acme\coher\.git\`,
		`C:\Sources\acme\coher\sous\.git\`,
		`C:\Sources\acme\knowledge base\.git\`,
		`C:\Sources\acme\web_portal\.git\`,
		`C:\Sources\acme\web_portal_main\.git`,
		`C:\Sources\Agregio\Scale Vpp\dispatch\.git\`,
		`C:\Sources\Sandbox\DemoApp\src\`,
		`C:\Sources\perso\coher\.git\`,
		`C:\Sources\casse\.git\`,
		`C:\Sources\p1\p2\p3\p4\p5\a6\.git\`,
		`C:\Sources\q1\q2\q3\q4\q5\q6\b7\.git\`,
	)
	d.entries[WindowsKey(testProfile+`\Lien`)] = []WindowsEntry{{Name: "proj", Folder: true}}
	d.entries[WindowsKey(testProfile+`\Lien\proj`)] = []WindowsEntry{{Name: ".git", Folder: true}}
	for _, c := range []string{testProfile + `\demo-control`, testProfile + `\Desktop\Travel Planificator\common\flights-mcp-server`,
		`C:\Sources\acme\coher`, `C:\Sources\acme\knowledge base`, `C:\Sources\acme\web_portal`,
		`C:\Sources\Agregio\Scale Vpp\dispatch`, `C:\Sources\perso\coher`, `C:\Sources\p1\p2\p3\p4\p5\a6`,
		testProfile + `\AppData\Local\x`, testProfile + `\scoop\buckets\main`} {
		d.repo(c)
	}
	d.git[WindowsKey(`C:\Sources\acme\web_portal_main`)] = [2]string{"C:/Sources/acme/web_portal_main",
		"C:/Sources/acme/web_portal/.git"}
	return d
}

func TestFindWindowsRepositoriesAlien(t *testing.T) {
	d := demo()
	var journal []string
	got := FindWindowsRepositories(testRules(), testProfile, d.disk(), func(s string) { journal = append(journal, s) })
	expected := []WindowsRepository{
		{`C:\Sources\acme\coher`, ""},
		{`C:\Sources\acme\knowledge base`, ""},
		{`C:\Sources\acme\web_portal`, ""},
		{`C:\Sources\acme\web_portal_main`, `C:\Sources\acme\web_portal`},
		{`C:\Sources\Agregio\Scale Vpp\dispatch`, ""},
		{`C:\Sources\p1\p2\p3\p4\p5\a6`, ""},
		{`C:\Sources\perso\coher`, ""},
		{testProfile + `\demo-control`, ""},
		{testProfile + `\Desktop\Travel Planificator\common\flights-mcp-server`, ""},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("trouvés :\n%v\nattendu :\n%v", got, expected)
	}
	// Paths with spaces reach git whole; never git in a found repository nor
	// under a pruned folder.
	if !contract.Contains(d.calls, `C:\Sources\acme\knowledge base`) {
		t.Errorf("appels git : %v", d.calls)
	}
	for _, a := range d.calls {
		if strings.Contains(a, `coher\sous`) || strings.Contains(a, "AppData") || strings.Contains(a, "scoop") {
			t.Errorf("git appelé dans %q", a)
		}
	}
	if len(journal) != 1 || !strings.Contains(journal[0], `C:\Sources\casse`) {
		t.Errorf("journal : %v", journal)
	}
}

func TestFindWindowsRepositoriesWithoutGit(t *testing.T) {
	d := demo()
	disk := d.disk()
	disk.Git = nil
	got := FindWindowsRepositories(testRules(), testProfile, disk, nil)
	var paths []string
	for _, x := range got {
		paths = append(paths, x.Path)
		if x.Main != "" {
			t.Errorf("principal sans git : %v", x)
		}
	}
	if !contract.Contains(paths, `C:\Sources\casse`) || !contract.Contains(paths, `C:\Sources\acme\web_portal_main`) {
		t.Errorf("sans git, chaque .git compte : %v", paths)
	}
}

func TestWindowsGitArguments(t *testing.T) {
	a := WindowsGitArguments(`C:\Sources\Agregio\Scale Vpp\dispatch`)
	if !reflect.DeepEqual(a, []string{"-C", `C:\Sources\Agregio\Scale Vpp\dispatch`, "rev-parse", "--show-toplevel",
		"--git-common-dir"}) {
		t.Errorf("%q", a)
	}
}

func TestDiscoverWindowsNamesAndConfig(t *testing.T) {
	d := demo()
	explicitList := []Pair{{"mien", `c:/sources/acme/coher`}, {"absent", `C:\Nulle\Part`}}
	resolve := func(p string) (string, bool) {
		c := WindowsPath(p)
		return c, c != "" && !strings.Contains(c, "Nulle")
	}
	var journal []string
	lines := DiscoverWindows(testRules(), testProfile, d.disk(), explicitList, nil, resolve,
		func(s string) { journal = append(journal, s) })
	names := map[string]string{}
	for _, l := range lines {
		names[l.Name] = l.Path + " (" + l.Source + ")"
	}
	expected := map[string]string{
		"mien":               `C:\sources\acme\coher (configuration)`,
		"dispatch":           `C:\Sources\Agregio\Scale Vpp\dispatch (root)`,
		"coher":              `C:\Sources\perso\coher (root)`,
		"knowledge-base":     `C:\Sources\acme\knowledge base (root)`,
		"web_portal":         `C:\Sources\acme\web_portal (root)`,
		"web_portal_main":    `C:\Sources\acme\web_portal_main (root)`,
		"a6":                 `C:\Sources\p1\p2\p3\p4\p5\a6 (root)`,
		"demo-control":       testProfile + `\demo-control (root)`,
		"flights-mcp-server": testProfile + `\Desktop\Travel Planificator\common\flights-mcp-server (root)`,
	}
	if !reflect.DeepEqual(names, expected) {
		var l []string
		for k, v := range names {
			l = append(l, k+" = "+v)
		}
		sort.Strings(l)
		t.Fatalf("noms :\n%s", strings.Join(l, "\n"))
	}
	if !contract.Contains(journal, `discovery: worktree C:\Sources\acme\web_portal_main attached to C:\Sources\acme\web_portal`) {
		t.Errorf("journal: %v", journal)
	}
}

func TestDiscoverWindowsDuplicateParentName(t *testing.T) {
	d := newDisk(`C:\Sources\acme\coher\.git\`, `C:\Sources\perso\coher\.git\`)
	d.repo(`C:\Sources\acme\coher`)
	d.repo(`C:\Sources\perso\coher`)
	lines := DiscoverWindows(testRules(), testProfile, d.disk(), nil, nil, nil, nil)
	if len(lines) != 2 || lines[0].Name != "coher" || lines[1].Name != "perso-coher" {
		t.Errorf("%v", lines)
	}
}

func TestCloudVolume(t *testing.T) {
	for name, expected := range map[string]bool{"Google Drive": true, "OneDrive - Acme": true, "Dropbox": true,
		"iCloud Drive": true, "OS": false, "DATA": false, "Fanxiang": false, "": false} {
		if CloudVolume(name) != expected {
			t.Errorf("%q : attendu %v", name, expected)
		}
	}
}

func TestDiscoverWindowsConfirmedDeeperFolders(t *testing.T) {
	if WindowsDepth != 6 {
		t.Fatalf("WindowsDepth = %d, want 6", WindowsDepth)
	}
	d := newDisk(
		`C:\Sources\acme\alpha\.git\`,
		`C:\Sources\p1\p2\p3\p4\p5\p6\p7\alpha\.git\`,
		`C:\Sources\p1\p2\p3\p4\p5\p6\p7\notes\`,
		`C:\Other\cfg\`,
	)
	d.repo(`C:\Sources\acme\alpha`)
	d.repo(`C:\Sources\p1\p2\p3\p4\p5\p6\p7\alpha`)
	resolve := func(p string) (string, bool) {
		c := WindowsPath(p)
		return c, c != "" && !strings.Contains(c, "Missing")
	}
	lines := DiscoverWindows(
		testRules(),
		testProfile,
		d.disk(),
		[]Pair{{"cfg", `C:\Other\cfg`}},
		[]string{
			`c:/other/cfg`,
			`C:\Sources\p1\p2\p3\p4\p5\p6\p7\alpha`,
			`C:\Sources\p1\p2\p3\p4\p5\p6\p7\notes`,
			`C:\Sources\p1\p2\p3\p4\p5\p6\p7\Missing`,
		},
		resolve,
		nil,
	)
	if len(lines) != 4 {
		t.Fatalf("expected 4 rows, got %+v", lines)
	}
	if lines[0].Source != "configuration" || lines[0].Name != "cfg" {
		t.Errorf("row 0: %+v", lines[0])
	}
	if lines[1].Source != "confirmed" || lines[1].Path != `C:\Sources\p1\p2\p3\p4\p5\p6\p7\alpha` || lines[1].Name != "alpha" {
		t.Errorf("row 1: %+v", lines[1])
	}
	if lines[2].Source != "confirmed" || lines[2].Path != `C:\Sources\p1\p2\p3\p4\p5\p6\p7\notes` || lines[2].Name != "notes" {
		t.Errorf("row 2: %+v", lines[2])
	}
	if lines[3].Source != "root" || lines[3].Path != `C:\Sources\acme\alpha` || lines[3].Name != "acme-alpha" {
		t.Errorf("row 3: %+v", lines[3])
	}
}
