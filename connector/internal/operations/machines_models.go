package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// TargetOf: the target of a machine from its declared system
// ("windows-amd64"); "" if the os or the arch is missing. The declared
// system mixes vocabularies (the arch of a Linux comes from uname: "x86_64",
// "aarch64"; the targets and Windows say "amd64", "arm64"): we bring it back
// to GOOS-GOARCH, like the connector's machine.BuildTarget.
func TargetOf(sy *machineSystem) string {
	if sy == nil || sy.absent || sy.OS.String() == "" || sy.Arch.String() == "" {
		return ""
	}
	osName := strings.ToLower(sy.OS.String())
	arch := ""
	switch strings.ToLower(sy.Arch.String()) {
	case "amd64", "x86_64":
		arch = "amd64"
	case "arm64", "aarch64":
		arch = "arm64"
	}
	if osName == "" || arch == "" {
		return ""
	}
	return osName + "-" + arch
}

// Late: "pas de binaire <target> en <version>" when the served version
// has no binary for a machine's platform — on condition that the version is
// meant for it (without a `machines` list, or with its machine in it: a
// version first set for one server does not concern a Windows machine). The
// incident behind it: four releases without a Windows binary, a Windows
// machine stuck on an old one without anything saying so.
// decodeOnboardingVersionsRaw decodes /api/v3/onboarding/agora/versions into
// apiv3.OnboardingVersions while preserving the distinction between an absent
// "machines" key (nil, applies to every machine) and an explicit null or
// non-array "machines" value (empty slice, applies to none).
func decodeOnboardingVersionsRaw(raw any, dst *apiv3.OnboardingVersions) {
	_ = decodeRawJSON(raw, dst)
	if dst.Machines == nil {
		var probe struct {
			Machines json.RawMessage `json:"machines"`
		}
		if decodeRawJSON(raw, &probe) == nil && len(bytes.TrimSpace(probe.Machines)) > 0 {
			empty := []string{}
			dst.Machines = &empty
		}
	}
}

func Late(served *apiv3.OnboardingVersions, target, machine string) string {
	if served == nil || target == "" || served.Version == "" {
		return ""
	}
	v := served.Version
	if served.Machines != nil {
		inside := false
		for _, x := range *served.Machines {
			if x == machine {
				inside = true
				break
			}
		}
		if !inside {
			return ""
		}
	}
	if served.Targets != nil {
		if _, ok := served.Targets[target]; ok {
			return ""
		}
	}
	return "no " + target + " binary in " + v
}

// ModelLine: the model that leaves without --model on an installation
// that spawns — `agora_model` (Odea's default, set by the server if it is
// in the catalogue), otherwise the `default` entry of the declared catalogue
// (the tool's default). "": the installation does not spawn.
func ModelLine(i *machineInstallation) string {
	if i == nil || i.absent || i.Capabilities == nil || i.Capabilities.absent {
		return ""
	}
	launch := i.Capabilities.Spawn
	if launch == nil || launch.absent || launch.State.String() != "yes" {
		return ""
	}
	tool := "not declared"
	if i.Declaration != nil && !i.Declaration.absent {
		for _, e := range i.Declaration.Models {
			if e.Default && e.ID.String() != "" {
				tool = e.ID.String()
				break
			}
		}
	}
	if am := i.AgoraModel.String(); am != "" {
		return "model without --model: " + am + " (Odea default); tool default: " + tool
	}
	return "model without --model: " + tool + " (tool default)"
}

type modelCatalogGroup struct {
	base     string
	ids      []string
	efforts  []string
	window   int64
	fallback bool
	agora    bool
	rank     int64
	cost     string
	marker   string
	desc     string
	order    int
}

func formatModelCatalogGroup(g *modelCatalogGroup) string {
	l := "    - " + g.base
	if len(g.efforts) > 0 {
		l += "-{" + strings.Join(g.efforts, ",") + "}"
	}
	var meta []string
	if g.agora {
		meta = append(meta, "★ Odea default")
	} else if g.fallback {
		meta = append(meta, "tool default")
	}
	if g.marker != "" {
		meta = append(meta, g.marker)
	}
	if g.cost != "" {
		meta = append(meta, g.cost)
	}
	if g.window >= 1_000_000 {
		meta = append(meta, "1 M")
	} else if g.window > 0 {
		meta = append(meta, fmt.Sprintf("%d k", g.window/1024))
	}
	if len(meta) > 0 {
		l += " [" + strings.Join(meta, " · ") + "]"
	}
	if g.desc != "" {
		l += " — " + g.desc
	}
	return l
}

var knownModelEfforts = map[string]bool{"low": true, "medium": true, "high": true, "xhigh": true, "max": true}

func splitModelEffort(id string) (string, string) {
	idx := strings.LastIndexByte(id, '-')
	if idx <= 0 {
		return id, ""
	}
	suf := strings.ToLower(id[idx+1:])
	if knownModelEfforts[suf] {
		return strings.ToLower(id[:idx]), suf
	}
	return id, ""
}

func resolveModelDesc(descriptions map[string]*modelDescription, id, key, agoraDefault string) *modelDescription {
	if descriptions == nil {
		return nil
	}
	f := descriptions[id]
	if key == id {
		return f
	}
	if agoraDefault != "" {
		if bAg, _ := splitModelEffort(agoraDefault); bAg == key {
			if fAg := descriptions[agoraDefault]; fAg != nil && !fAg.absent {
				f = fAg
			}
		}
	}
	if fMed := descriptions[key+"-medium"]; fMed != nil && !fMed.absent && (agoraDefault == "" || !strings.HasPrefix(strings.ToLower(agoraDefault), key+"-")) {
		f = fMed
	}
	return f
}

func sortModelCatalogGroups(list []*modelCatalogGroup) {
	for k := 1; k < len(list); k++ {
		cur := list[k]
		j := k - 1
		for j >= 0 && (list[j].rank > cur.rank || (list[j].rank == cur.rank && list[j].order > cur.order)) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = cur
	}
}

func newModelCatalogGroup(i *machineInstallation, e declaredModel, key, id, agoraDefault string, order int) *modelCatalogGroup {
	g := &modelCatalogGroup{base: key, rank: 90, order: order}
	if f := resolveModelDesc(i.ModelDescriptions, id, key, agoraDefault); f != nil && !f.absent {
		if r, ok := f.Rank.Int64(); ok {
			g.rank = r
		}
		g.cost = f.Cost.String()
		g.marker = f.Benchmark.String()
		g.desc = f.Description.String()
	}
	if w, ok := e.Window.Int64(); ok && w > 0 {
		g.window = w
	}
	return g
}

// ModelCatalogLines: for `agora postes --modeles`, details the tool's
// models sorted from the lightest to the strongest according to the server's
// `descriptions_modeles`, grouping the effort variants of a same base model
// to stay concise and readable by agents.
func ModelCatalogLines(i *machineInstallation) []string {
	if i == nil || i.absent || i.Declaration == nil || i.Declaration.absent {
		return nil
	}
	agoraDefault := i.AgoraModel.String()
	raws := i.Declaration.Models
	baseAccount := map[string]int{}
	for _, e := range raws {
		if id := e.ID.String(); id != "" {
			if b, ef := splitModelEffort(id); ef != "" {
				baseAccount[b]++
			}
		}
	}
	byKey := map[string]*modelCatalogGroup{}
	var list []*modelCatalogGroup
	for _, e := range raws {
		id := e.ID.String()
		if id == "" {
			continue
		}
		b, ef := splitModelEffort(id)
		key := id
		if ef != "" && baseAccount[b] >= 2 {
			key = b
		}
		g := byKey[key]
		if g == nil {
			g = newModelCatalogGroup(i, e, key, id, agoraDefault, len(list))
			byKey[key] = g
			list = append(list, g)
		}
		g.ids = append(g.ids, id)
		if ef != "" && baseAccount[b] >= 2 {
			g.efforts = append(g.efforts, ef)
		}
		if e.Default {
			g.fallback = true
		}
		if agoraDefault != "" && id == agoraDefault {
			g.agora = true
		}
	}
	sortModelCatalogGroups(list)
	var out []string
	for _, g := range list {
		out = append(out, formatModelCatalogGroup(g))
	}
	return out
}
