package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// Linux reports uname arches (x86_64, aarch64) where targets and Windows say amd64, arm64: mapped back to GOOS-GOARCH, as machine.BuildTarget does.
func TargetOf(sy *apiv3.MachineSystem) string {
	if sy == nil || sy.OS == "" || sy.Arch == "" {
		return ""
	}
	osName := strings.ToLower(sy.OS)
	arch := ""
	switch strings.ToLower(sy.Arch) {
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

// An absent "machines" key applies to every machine; an explicit null or non-array value applies to none.
func decodeOnboardingVersionsRaw(raw json.RawMessage, dst *apiv3.OnboardingVersions) {
	_ = decodeRawJSON(bytes.TrimSpace(raw), dst)
	if dst.Machines == nil {
		var probe struct {
			Machines json.RawMessage `json:"machines"`
		}
		if decodeRawJSON(bytes.TrimSpace(raw), &probe) == nil && len(bytes.TrimSpace(probe.Machines)) > 0 {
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

func parseInstallationModels(i *apiv3.MachineInstallation) []apiv3.InstallationModel {
	if i == nil || i.Declaration == nil {
		return nil
	}
	rawModels, ok := i.Declaration["models"]
	if !ok || len(bytes.TrimSpace(rawModels)) == 0 {
		return nil
	}
	var models []apiv3.InstallationModel
	_ = decodeRuntimeJSON(rawModels, &models)
	return models
}

func ModelLine(i *apiv3.MachineInstallation) string {
	if i == nil || i.Capabilities == nil {
		return ""
	}
	launch, ok := i.Capabilities["odea/host.session.spawn"]
	if !ok || launch.State != apiv3.CapabilityAnswerYes {
		return ""
	}
	tool := "not declared"
	for _, e := range parseInstallationModels(i) {
		if e.Default != nil && *e.Default && e.ID != "" {
			tool = e.ID
			break
		}
	}
	if am := derefStr(i.AgoraModel); am != "" {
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

func resolveModelDescKey(descriptions map[string]apiv3.ModelDescription, id, key, agoraDefault string) (string, bool) {
	if descriptions == nil {
		return "", false
	}
	chosen, ok := id, false
	if _, exists := descriptions[id]; exists {
		ok = true
	}
	if key == id {
		return chosen, ok
	}
	if agoraDefault != "" {
		if bAg, _ := splitModelEffort(agoraDefault); bAg == key {
			if _, exists := descriptions[agoraDefault]; exists {
				chosen, ok = agoraDefault, true
			}
		}
	}
	if _, exists := descriptions[key+"-medium"]; exists && (agoraDefault == "" || !strings.HasPrefix(strings.ToLower(agoraDefault), key+"-")) {
		chosen, ok = key+"-medium", true
	}
	return chosen, ok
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

func newModelCatalogGroup(i *apiv3.MachineInstallation, rawDescs json.RawMessage, e apiv3.InstallationModel, key, id, agoraDefault string, order int) *modelCatalogGroup {
	g := &modelCatalogGroup{base: key, rank: 90, order: order}
	if descKey, ok := resolveModelDescKey(i.ModelDescriptions, id, key, agoraDefault); ok {
		if d := i.ModelDescriptions[descKey]; d.Rank != 0 {
			g.rank = int64(d.Rank)
		} else if r, ok := rawIntField(rawDescs, descKey, "rank"); ok {
			g.rank = r
		}
		// Legacy servers also served cost, benchmark and description next to rank.
		g.cost = rawStringField(rawDescs, descKey, "cost")
		g.marker = rawStringField(rawDescs, descKey, "benchmark")
		g.desc = rawStringField(rawDescs, descKey, "description")
	}
	if len(bytes.TrimSpace(e.Window)) > 0 {
		var w strictInt
		if json.Unmarshal(e.Window, &w) == nil {
			if val, ok := w.Int64(); ok && val > 0 {
				g.window = val
			}
		}
	}
	return g
}

// rawDescs: a legacy server's loosely typed model descriptions still reach the catalog.
func ModelCatalogLines(i *apiv3.MachineInstallation, rawDescs json.RawMessage) []string {
	raws := parseInstallationModels(i)
	if len(raws) == 0 {
		return nil
	}
	agoraDefault := derefStr(i.AgoraModel)
	baseAccount := map[string]int{}
	for _, e := range raws {
		if e.ID != "" {
			if b, ef := splitModelEffort(e.ID); ef != "" {
				baseAccount[b]++
			}
		}
	}
	byKey := map[string]*modelCatalogGroup{}
	var list []*modelCatalogGroup
	for _, e := range raws {
		id := e.ID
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
			g = newModelCatalogGroup(i, rawDescs, e, key, id, agoraDefault, len(list))
			byKey[key] = g
			list = append(list, g)
		}
		g.ids = append(g.ids, id)
		if ef != "" && baseAccount[b] >= 2 {
			g.efforts = append(g.efforts, ef)
		}
		if e.Default != nil && *e.Default {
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
