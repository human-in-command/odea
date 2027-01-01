package installation

// Detection is read only: it changes nothing on the machine.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/claude"
)

var reNonMachineChars = regexp.MustCompile(`[^a-z0-9-]`)

// DefaultName: `hostname -s` in lowercase, like `agora-enroll`.
func DefaultName() string {
	h, _ := os.Hostname()
	h = strings.ToLower(strings.SplitN(h, ".", 2)[0])
	h = strings.Trim(reNonMachineChars.ReplaceAllString(h, "-"), "-")
	if len(h) > 63 {
		h = h[:63]
	}
	if h == "" {
		return "machine"
	}
	return h
}

type Context struct {
	Conf          *config.MachineConfig
	MachineName   string
	Enrolled      bool
	Choices       connector.Choices
	LegacyInstall *LegacyEnv
}

func toolLabel(o contract.Tool) string {
	if l, ok := o.(interface{ Label() string }); ok {
		return l.Label()
	}
	return o.Name()
}

func Detect(ctx Context, m contract.Machine) *Detection {
	d := &Detection{MachineName: ctx.MachineName, Enrolled: ctx.Enrolled}
	checked := func(kind, key string) bool {
		return ctx.Choices == nil || connector.ChosenState(ctx.Choices, kind, key) != "excluded"
	}
	conf := ctx.Conf
	if conf == nil {
		conf = &config.MachineConfig{}
	}
	c := connector.New(conf, "", m, silent)
	c.Detect()
	inst := c.Installations()
	for _, o := range c.Tools {
		i := inst[o.Name()]
		if i == nil {
			continue
		}
		lib := toolLabel(o)
		if i.Version != "" {
			lib += " " + i.Version
		}
		d.Items = append(d.Items, Item{ID: "outil:" + o.Name(), Kind: KindTool, Key: o.Name(),
			Label: lib, Detail: i.Binary, Checked: checked("tools", o.Name())})
		if d.binaries == nil {
			d.binaries = map[string]string{}
		}
		d.binaries[o.Name()] = i.Binary
	}
	if !foundTool(d) {
		d.KnownTools = knownTools(c.Tools)
	}
	rules := c.RawRules()
	var roots, allRepos []string
	if rules != nil {
		roots = rules.Roots
		for n, r := range rules.Roots {
			sub := *rules
			sub.Roots = []string{r}
			repos := machine.FindRepositories(&sub, nil)
			allRepos = append(allRepos, repos...)
			d.Items = append(d.Items, Item{ID: fmt.Sprintf("racine:%d", n), Kind: KindRoot, Key: r,
				Label: r, Detail: summarizeRepositories(r, repos), Checked: checked("roots", r)})
		}
	}
	// One checkbox per repository, if a detected tool only spawns in a
	// ticked repository (claude-code, cursor-agent).
	approval, claudeTrust := false, func(string) bool { return false }
	for _, o := range c.Tools {
		if inst[o.Name()] == nil {
			continue
		}
		if _, ok := o.(contract.RepositoryApproval); ok {
			approval = true
		}
		if j, ok := o.(interface{ ClaudeTrust() func(string) bool }); ok {
			claudeTrust = j.ClaudeTrust()
		}
	}
	if approval {
		d.Items = append(d.Items, RootTrustItems(roots, ctx.Choices)...)
		repos := RepositoryItems(allRepos, ctx.Choices, claudeTrust)
		d.Items = append(d.Items, repos...)
		d.Approved = newlyApproved(repos)
	}
	for n, cpt := range c.DetectedAccounts(ctx.MachineName) {
		lib := cpt.ProviderLabel + " — " + cpt.Label
		d.Items = append(d.Items, Item{ID: fmt.Sprintf("compte:%d", n), Kind: KindAccount, Key: cpt.Key,
			Label: lib, Detail: cpt.Mask, Checked: cpt.Key == "" || checked("tool_accounts", cpt.Key)})
	}
	for n, e := range dockerEnvironments(roots) {
		d.Items = append(d.Items, Item{ID: fmt.Sprintf("env:%d", n), Kind: KindEnvironment, Key: e[0],
			Label: e[0], Detail: e[1],
			Checked: connector.ChosenState(ctx.Choices, "roots", e[0]) != "confirmed"})
	}
	if machine.Exists("/.dockerenv") {
		d.Notes = append(d.Notes, "this machine is running inside a Docker container (/.dockerenv)")
	}
	if ctx.LegacyInstall != nil {
		AddOldInstall(d, DetectLegacyInstall(ctx.LegacyInstall))
	}
	return d
}

func foundTool(d *Detection) bool {
	for _, e := range d.Items {
		if e.Kind == KindTool {
			return true
		}
	}
	return false
}

// Claude's desktop app is left out: Odea sees it, but has no session of it. Each tool name
// appears once, without its form (`Cursor (IDE)` is `Cursor`).
func knownTools(tools []contract.Tool) []string {
	var out []string
	seen := map[string]bool{}
	for _, o := range tools {
		if o.Name() == claude.DesktopTool {
			continue
		}
		name, _, _ := strings.Cut(toolLabel(o), " (")
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// The elements of the old installation are never ticked: the human ticks them.
func AddOldInstall(d *Detection, a *LegacyInstall) {
	d.legacy = a
	for i, x := range a.Items {
		d.Items = append(d.Items, Item{ID: fmt.Sprintf("ancien:%d", i), Kind: KindLegacy,
			Label: x.Label, Detail: x.Detail})
	}
	d.Notes = append(d.Notes, a.Notes...)
}

func RootTrustItems(roots []string, choices connector.Choices) []Item {
	var out []Item
	for n, r := range roots {
		out = append(out, Item{ID: fmt.Sprintf("racine_confiance:%d", n), Kind: KindTrustedRoot, Key: r,
			Label: r, Checked: connector.ChosenState(choices, "trusted_roots", r) == "confirmed"})
	}
	return out
}

// Ticking order: Odea's box (--revoir), then Claude Code's own trust (read only), then a
// trusted root (implicit). Any other repository waits for the human.
func RepositoryItems(repos []string, choices connector.Choices, claudeTrust func(string) bool) []Item {
	var out []Item
	seenSet := map[string]bool{}
	for _, p := range repos {
		key := machine.RepositoryKey(p)
		if key == "" || seenSet[key] {
			continue
		}
		seenSet[key] = true
		claude := claudeTrust != nil && claudeTrust(p)
		checked := claude
		if e := connector.ChosenState(choices, "repositories", key); e != "detected" {
			checked = e == "confirmed"
		}
		detail, implicit := "", false
		trusted := claude && connector.ChosenState(choices, "repositories", key) == "detected"
		if claude {
			detail = "already trusted by Claude Code"
		}
		if e := connector.ChosenState(choices, "repositories", key); e == "detected" && !claude {
			if r, ok := machine.UnderRepositoryRoot(key, connector.TrustedRoots(choices)); ok {
				checked, implicit = true, true
				detail = "approved via new-project trust on " + r
			}
		}
		out = append(out, Item{ID: fmt.Sprintf("depot:%d", len(out)), Kind: KindRepository, Key: key,
			Label: p, Detail: detail, Checked: checked, implicit: implicit, trusted: trusted})
	}
	return out
}

func newlyApproved(items []Item) []string {
	var out []string
	for _, e := range items {
		if e.trusted {
			out = append(out, e.Label)
		}
	}
	return out
}

func summarizeRepositories(root string, repos []string) string {
	if len(repos) == 0 {
		return "no git project found"
	}
	var names []string
	for _, p := range repos {
		r := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(p, root), "/"), `\`)
		if r == "" {
			r = filepath.Base(p)
		}
		names = append(names, r)
	}
	if len(names) > 6 {
		names = append(names[:6], "…")
	}
	return fmt.Sprintf("%d project(s): %s", len(repos), strings.Join(names, ", "))
}

func dockerEnvironments(roots []string) [][2]string {
	var out [][2]string
	seenSet := map[string]bool{}
	add := func(p, why string) {
		p = machine.RealPath(p)
		if seenSet[p] || p == "/" {
			return
		}
		if _, ok := machine.UnderRoot(p, roots); !ok {
			return
		}
		for _, r := range roots {
			if p == r {
				return
			}
		}
		seenSet[p] = true
		out = append(out, [2]string{p, why})
	}
	for _, p := range []string{filepath.Join(home(), ".local", "share", "docker"), "/var/lib/docker"} {
		if isDir(p) {
			add(p, "Docker data")
		}
	}
	for _, m := range dockerMounts() {
		add(m[0], "mounted in container "+m[1])
	}
	return out
}

// Read only, with a 5 s limit: docker may be missing or refuse, which yields nothing.
func dockerMounts() [][2]string {
	exe, err := exec.LookPath("docker")
	if err != nil || config.Read().NoDocker {
		return nil
	}
	ctx, end := context.WithTimeout(context.Background(), 5*time.Second)
	defer end()
	ids, err := exec.CommandContext(ctx, exe, "ps", "-q").Output()
	if err != nil || len(strings.Fields(string(ids))) == 0 {
		return nil
	}
	args := append([]string{"inspect", "--format", `{{.Name}}{{range .Mounts}} {{.Source}}{{end}}`}, strings.Fields(string(ids))...)
	raw, err := exec.CommandContext(ctx, exe, args...).Output()
	if err != nil {
		return nil
	}
	var out [][2]string
	for _, l := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(l)
		if len(fields) < 2 {
			continue
		}
		for _, s := range fields[1:] {
			if strings.HasPrefix(s, "/") {
				out = append(out, [2]string{s, strings.TrimPrefix(fields[0], "/")})
			}
		}
	}
	return out
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
