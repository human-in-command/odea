package connector

// What, on the machine, still describes the old Odea — the skills each
// served tool reads and the guides of its repositories (package perimes).
// Detected at the pace of discovery (end of Reread), never at each session;
// declared with the installation (`stale` of PUT /api/v3/connector/installations),
// which the welcome sheet reads; served to `odea etat` by the `outils`
// signal. Reporting only: nothing is erased or rewritten.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/stale"
)

// StaleDeclarationEntry is the exact wire shape accepted by PUT /api/v3/connector/installations.
type StaleDeclarationEntry struct {
	Kind       string   `json:"kind"`
	Path       string   `json:"path"`
	Repository *string  `json:"repository"`
	Lines      []int    `json:"lines"`
	Reasons    []string `json:"reasons"`
}

// StaleServiceEntry is a stale file reported by the service `tools` signal for `odea state`.
type StaleServiceEntry struct {
	Kind    string   `json:"kind"`
	Path    string   `json:"path"`
	Lines   []int    `json:"lines"`
	Reasons []string `json:"reasons"`
	Tools   []string `json:"tools"`
}

// detectStale: for each served tool, its skills (contract.SkillsRead) and
// the guides of the repositories of its last discovery, perimes.Max at most;
// true if something changed.
func (c *Connector) detectStale() bool {
	home := machine.PersonalFolder()
	newList := map[string][]stale.Finding{}
	var report []string
	for _, name := range c.ServedTools() {
		var l []stale.Finding
		if s, ok := c.tool(name).(contract.SkillsRead); ok {
			l = append(l, stale.Skills(s.SkillDirs())...)
		}
		c.mu.Lock()
		var paths []string
		for _, d := range c.repos[name].detail {
			paths = append(paths, d.Path)
		}
		c.mu.Unlock()
		l = append(l, stale.Guides(paths, home)...)
		if len(l) > stale.Max {
			l = l[:stale.Max]
		}
		newList[name] = l
		if len(l) > 0 {
			report = append(report, fmt.Sprintf("%s %d", name, len(l)))
		}
	}
	c.mu.Lock()
	change := !reflect.DeepEqual(c.perimes, newList)
	c.perimes = newList
	c.mu.Unlock()
	if change {
		if len(report) == 0 {
			c.Journal("stale: no legacy Odea files")
		} else {
			c.Journal("stale: files from previous Odea: " + strings.Join(report, ", "))
		}
	}
	return change
}

// Stale: what the last detection found for tool `nom`.
func (c *Connector) Stale(name string) []stale.Finding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]stale.Finding(nil), c.perimes[name]...)
}

func nonNilSlice[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return slices.Clone(l)
}

// staleViewOf: the declared form, `{kind, path, repository, lines, reasons}`
// and NO other field (the server route is `extra=forbid`).
func staleViewOf(l []stale.Finding) []StaleDeclarationEntry {
	out := make([]StaleDeclarationEntry, 0, len(l))
	for _, p := range l {
		out = append(out, StaleDeclarationEntry{
			Kind:       p.Kind,
			Path:       p.Path,
			Repository: textOrNonePtr(p.Repository),
			Lines:      nonNilSlice(p.Lines),
			Reasons:    nonNilSlice(p.Patterns),
		})
	}
	return out
}

// StaleView: for `odea etat`, each file once, with the tools that read it,
// sorted by path.
func (c *Connector) StaleView() []StaleServiceEntry {
	type entry struct {
		p     stale.Finding
		tools []string
	}
	par := map[string]*entry{}
	for _, name := range c.ServedTools() {
		for _, p := range c.Stale(name) {
			if e, ok := par[p.Path]; ok {
				e.tools = append(e.tools, name)
				continue
			}
			par[p.Path] = &entry{p, []string{name}}
		}
	}
	paths := make([]string, 0, len(par))
	for k := range par {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	out := make([]StaleServiceEntry, 0, len(paths))
	for _, k := range paths {
		e := par[k]
		out = append(out, StaleServiceEntry{
			Kind:    e.p.Kind,
			Path:    e.p.Path,
			Lines:   nonNilSlice(e.p.Lines),
			Reasons: nonNilSlice(e.p.Patterns),
			Tools:   e.tools,
		})
	}
	return out
}

// StaleFromResponse decodes the service's stale entries from a JSON-decoded socket response.
func StaleFromResponse(v any) []StaleServiceEntry {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []StaleServiceEntry
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// StaleLines: the "Périmés sur cette machine" section of `odea etat`,
// one file per line with its lines and patterns.
func StaleLines(view []StaleServiceEntry) []string {
	if len(view) == 0 {
		return []string{"stale on this machine: none"}
	}
	out := []string{fmt.Sprintf("Stale on this machine (%d): they describe the old Odea; the welcome sheet and odea help are authoritative", len(view))}
	for _, e := range view {
		l := "  " + e.Path
		if len(e.Lines) > 0 {
			lines := make([]string, len(e.Lines))
			for i, n := range e.Lines {
				lines[i] = fmt.Sprint(n)
			}
			l += " l. " + strings.Join(lines, ", ")
		}
		what := "Odea skill"
		if len(e.Reasons) > 0 {
			what = strings.Join(e.Reasons, ", ")
		}
		l += ": " + what
		if len(e.Tools) > 0 {
			l += " (" + e.Kind + ", " + strings.Join(e.Tools, ", ") + ")"
		}
		out = append(out, l)
	}
	return out
}
