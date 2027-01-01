package installation

// Instruction files that still describe Agora v1. The old pattern list is used, not only
// the v1 marks: a file imported by `@path` was missed otherwise. Reporting only: read only,
// nothing is rewritten, and a symbolic link is never followed.

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/stale"
)

func LinesText(l []int) string {
	if len(l) == 0 {
		return ""
	}
	n := make([]string, len(l))
	for i, x := range l {
		n[i] = fmt.Sprint(x)
	}
	return " l. " + strings.Join(n, ", ")
}

func ListInstructions(repos []string, home string) []string {
	var out []string
	for _, p := range stale.Guides(repos, home) {
		out = append(out, fmt.Sprintf("%s%s: describes legacy Agora (%s), review recommended",
			p.Path, LinesText(p.Lines), strings.Join(p.Patterns, ", ")))
	}
	return out
}

// Repositories declared by hand in config.json: the only ones a Windows machine knows.
func ExplicitRepositories(conf *config.MachineConfig, retained map[string]bool) []string {
	var out []string
	seenSet := map[string]bool{}
	if conf == nil {
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(conf.Tools)) {
		tc := conf.Tools[name]
		if !retained[name] || tc == nil {
			continue
		}
		for _, repo := range slices.Sorted(maps.Keys(tc.Repositories)) {
			real := machine.RealPath(machine.Expand(tc.Repositories[repo]))
			if machine.IsDir(real) && !seenSet[real] {
				seenSet[real] = true
				out = append(out, real)
			}
		}
	}
	return out
}

func rootRepositories(rules *contract.Rules, kept func(string) bool) []string {
	if rules == nil {
		return nil
	}
	seenSet := map[string]bool{}
	for _, r := range rules.Roots {
		if !kept(r) {
			continue
		}
		sub := *rules
		sub.Roots = []string{r}
		for _, d := range machine.FindRepositories(&sub, nil) {
			seenSet[d] = true
		}
	}
	out := make([]string, 0, len(seenSet))
	for d := range seenSet {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func (in *installation) reportInstructions(retained map[string]bool, keptRoot func(string) bool, av *Progress) {
	conf := in.localConf()
	rules := connector.New(conf, "", in.o.Computer, silent).RawRules()
	repos := append(rootRepositories(rules, keptRoot), ExplicitRepositories(conf, retained)...)
	lines := ListInstructions(repos, machine.PersonalFolder())
	if len(lines) == 0 {
		return
	}
	av.Start("Project instructions")
	for _, l := range lines {
		av.Row(l)
		av.Report("instructions : " + l)
	}
	av.Succeed()
}
