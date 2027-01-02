package installation

// Leftovers of the Agora v1 client, recognized one by one: never `~/.config/agora` as a whole
// (other tools may use it), nothing ticked by default (`--oui` cleans nothing), a still valid
// token revoked on the server before it is erased, a symbolic link removed, never followed.

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"odea/connector/internal/contract"
)

type TokenState int

const (
	TokenUnverifiable TokenState = iota
	TokenValid
	TokenRejected
)

type Process struct {
	PID     int
	Command string
}

type NamedHooks struct {
	Name  string
	Hooks contract.OldHooksCleaner
}

type LegacyEnv struct {
	Home           string
	Hooks          []NamedHooks
	CurrentToken   string
	CurrentMachine string
	Process        func() []Process
	CommandOf      func(pid int) string // read again right before stopping
	Kill           func(pid int) error
	Systemctl      func(args ...string) error
	Identifier     func(token string) (machine string, currentState TokenState)
	Revoke         func(token string) error

	Skills []NamedSkill
}

type Legacy struct {
	Kind    string
	Label   string
	Detail  string
	Checked bool // always false: the human ticks
	Paths   []string
	Root    string
	PIDs    []int
	hooks   contract.OldHooksCleaner
	token   string
	Revoke  bool
	Machine string
}

type LegacyInstall struct {
	Items []Legacy
	Notes []string
}

const maxShown = 6

func summarizeList(l []string) string {
	if len(l) > maxShown {
		return strings.Join(l[:maxShown], "\n") + fmt.Sprintf("\n… and %d more", len(l)-maxShown)
	}
	return strings.Join(l, "\n")
}

func DetectLegacyInstall(env *LegacyEnv) *LegacyInstall {
	a := &LegacyInstall{}
	if env == nil || env.Home == "" {
		return a
	}
	for _, nh := range env.Hooks {
		f, cmds, err := nh.Hooks.OldHooks()
		if err != nil {
			a.Notes = append(a.Notes, fmt.Sprintf("hooks %s unreadable (%v): left untouched", nh.Name, err))
			continue
		}
		if len(cmds) == 0 {
			continue
		}
		a.Items = append(a.Items, Legacy{Kind: "hooks",
			Label:  fmt.Sprintf("Remove %d hook(s) from the previous installation of %s", len(cmds), f),
			Detail: summarizeList(cmds), hooks: nh.Hooks})
	}
	if r := detectRelays(env); r != nil {
		a.Items = append(a.Items, *r)
	}
	for _, d := range []string{filepath.Join(".local", "share", "agora"), filepath.Join(".cache", "agora-relay")} {
		if x := detectFolder(env.Home, d); x != nil {
			a.Items = append(a.Items, *x)
		}
	}
	detectTokens(env, a)
	for _, s := range env.Skills {
		detectSkill(s, a)
	}
	return a
}

func detectRelays(env *LegacyEnv) *Legacy {
	x := &Legacy{Kind: "relais"}
	var lines []string
	if env.Process != nil {
		for _, p := range env.Process() {
			if strings.Contains(p.Command, "agora-relay") {
				x.PIDs = append(x.PIDs, p.PID)
				lines = append(lines, fmt.Sprintf("process %d: %s", p.PID, truncate(p.Command, 120)))
			}
		}
	}
	units := filepath.Join(env.Home, ".config", "systemd", "user")
	if files, err := os.ReadDir(units); err == nil {
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".service") {
				continue
			}
			p := filepath.Join(units, f.Name())
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if strings.Contains(f.Name(), "agora-relay") || strings.Contains(string(b), "agora-relay") {
				x.Paths = append(x.Paths, p)
				lines = append(lines, "unit "+p)
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	x.Label = "Stop and remove legacy agora-relay"
	x.Detail = summarizeList(lines)
	return x
}

func truncate(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func detectFolder(home, rel string) *Legacy {
	root := filepath.Join(home, rel)
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() {
		return nil
	}
	var files []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() { // file or link: never followed (WalkDir does not follow)
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	var shown []string
	for _, f := range files {
		r, _ := filepath.Rel(root, f)
		shown = append(shown, r)
	}
	x := &Legacy{Kind: "dossier", Paths: files, Root: root,
		Label:  fmt.Sprintf("Delete %s (%d file(s) from legacy installation)", root, len(files)),
		Detail: summarizeList(shown)}
	if len(files) == 0 {
		x.Label = "Delete " + root + " (empty)"
	}
	return x
}

func detectTokens(env *LegacyEnv, a *LegacyInstall) {
	folder := filepath.Join(env.Home, ".config", "agora")
	if keys, _ := filepath.Glob(filepath.Join(folder, "identity*.txt")); len(keys) > 0 {
		for _, c := range keys {
			a.Notes = append(a.Notes, filepath.Base(c)+" (~/.config/agora) kept: v1 archive key (purging it is an admin decision)")
		}
	}
	candidates := []string{filepath.Join(folder, "token")}
	v1, _ := filepath.Glob(filepath.Join(folder, "token.v1-*"))
	sort.Strings(v1)
	candidates = append(candidates, v1...)
	for _, p := range candidates {
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		token := strings.TrimSpace(string(b))
		name := "~/.config/agora/" + filepath.Base(p)
		if token == "" {
			a.Items = append(a.Items, Legacy{Kind: "jeton", Paths: []string{p},
				Label: "Erase " + name + " (empty)"})
			continue
		}
		if env.CurrentToken != "" && token == env.CurrentToken {
			a.Notes = append(a.Notes, name+" kept: this is the current installation's token")
			continue
		}
		currentState := TokenUnverifiable
		var machineName string
		if env.Identifier != nil {
			machineName, currentState = env.Identifier(token)
		}
		switch currentState {
		case TokenRejected:
			a.Items = append(a.Items, Legacy{Kind: "jeton", Paths: []string{p}, token: token,
				Label: "Delete " + name + " (token refused by Odea: already inactive)"})
		case TokenValid:
			if machineName != "" && machineName == env.CurrentMachine {
				a.Notes = append(a.Notes, fmt.Sprintf("%s kept: still-valid token for this same machine (%s); if unused, revoke it in the Machines view", name, machineName))
				continue
			}
			a.Items = append(a.Items, Legacy{Kind: "jeton", Paths: []string{p}, token: token,
				Revoke: true, Machine: machineName,
				Label:  fmt.Sprintf("Revoke and delete %s (still-valid token for machine %s)", name, machineName),
				Detail: "revoked on Odea first; if revocation fails, the file is kept"})
		default:
			a.Notes = append(a.Notes, name+" kept: Odea could not verify if it is still valid (rerun odea install --review to remove it)")
		}
	}
}

func CleanLegacyInstall(env *LegacyEnv, a *LegacyInstall, checked func(int) bool) []string {
	var out []string
	if a == nil {
		return nil
	}
	for i, x := range a.Items {
		if !checked(i) {
			continue
		}
		switch x.Kind {
		case "hooks":
			l, err := x.hooks.RemoveOldHooks()
			if err != nil {
				out = append(out, fmt.Sprintf("hooks: nothing removed (%v)", err))
			} else {
				out = append(out, l)
			}
		case "relais":
			out = append(out, stopRelays(env, x)...)
		case "dossier", "skill":
			out = append(out, deleteLists(x.Root, x.Paths)...)
		case "jeton":
			out = append(out, eraseToken(env, x))
		}
	}
	return out
}

func stopRelays(env *LegacyEnv, x Legacy) []string {
	var out []string
	for _, u := range x.Paths {
		name := filepath.Base(u)
		if env.Systemctl != nil {
			if err := env.Systemctl("--user", "disable", "--now", name); err != nil {
				out = append(out, fmt.Sprintf("unit %s: stop refused (%v)", name, err))
			}
		}
		if err := os.Remove(u); err != nil && !os.IsNotExist(err) {
			out = append(out, fmt.Sprintf("unit %s kept (%v)", u, err))
		} else {
			out = append(out, "unit removed: "+u)
		}
	}
	if len(x.Paths) > 0 && env.Systemctl != nil {
		_ = env.Systemctl("--user", "daemon-reload")
	}
	for _, pid := range x.PIDs {
		cmd := ""
		if env.CommandOf != nil {
			cmd = env.CommandOf(pid)
		}
		if !strings.Contains(cmd, "agora-relay") {
			out = append(out, fmt.Sprintf("process %d: already stopped (or no longer the relay), left untouched", pid))
			continue
		}
		if env.Kill == nil {
			continue
		}
		if err := env.Kill(pid); err != nil {
			out = append(out, fmt.Sprintf("process %d: cannot stop (%v)", pid, err))
		} else {
			out = append(out, fmt.Sprintf("process %d (agora-relay) stopped", pid))
		}
	}
	return out
}

// Deletes the listed files, then only the folders left empty under the root, deepest first.
// A folder that still holds something is kept and reported.
func deleteLists(root string, files []string) []string {
	var out []string
	n := 0
	folders := map[string]bool{}
	for _, f := range files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			out = append(out, fmt.Sprintf("%s kept (%v)", f, err))
			continue
		}
		n++
		for d := filepath.Dir(f); d != filepath.Dir(d); d = filepath.Dir(d) {
			folders[d] = true
		}
	}
	var l []string
	for d := range folders {
		if root != "" && (d == root || strings.HasPrefix(d, root+string(filepath.Separator))) {
			l = append(l, d)
		}
	}
	if root != "" && !folders[root] {
		l = append(l, root)
	}
	sort.Slice(l, func(i, j int) bool { return len(l[i]) > len(l[j]) })
	for _, d := range l {
		_ = os.Remove(d)
	}
	out = append(out, fmt.Sprintf("%d file(s) deleted under %s", n, root))
	if root != "" {
		if _, err := os.Lstat(root); err == nil {
			out = append(out, root+": unlisted files remain, kept")
		}
	}
	return out
}

func eraseToken(env *LegacyEnv, x Legacy) string {
	p := x.Paths[0]
	name := "~/.config/agora/" + filepath.Base(p)
	if x.Revoke {
		if env.Revoke == nil {
			return name + " kept: cannot revoke here"
		}
		if err := env.Revoke(x.token); err != nil {
			return fmt.Sprintf("%s kept: revocation refused (%v); revoke it in the Machines view (machine %s), then rerun", name, err, x.Machine)
		}
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Sprintf("%s kept (%v)", name, err)
	}
	if x.Revoke {
		return fmt.Sprintf("token for machine %s revoked in Odea, %s deleted", x.Machine, name)
	}
	return name + " deleted"
}

func userSystemctl(args ...string) error {
	if WithoutActivation() {
		return nil
	}
	exe, err := exec.LookPath("systemctl")
	if err != nil {
		return nil
	}
	if out, err := exec.Command(exe, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%v : %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
