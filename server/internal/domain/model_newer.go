package domain

import (
	"slices"
	"strings"
)

// A newer model of a family the grid already ranks (#1742). A family is one {version}
// line of the grid: the grid names no model of it that no machine declares yet, and a
// line naming a model outright keeps a newer one out until the owner chooses it.

// NewerModel says that a newer model of the family serving a level is declared and unused.
type NewerModel struct {
	Tool     string
	Provider string
	Rank     int
	// Model is the newer model as a machine declares it, Used the one serving the level.
	Model string
	Used  string
	// ChoiceID is the model_id of the per-level choice that adopts it.
	ChoiceID string
	// Machines declare the newer model, out of MachinesTotal that declare either one.
	// The others have no model of this subscription left at this level once it is chosen.
	Machines      int
	MachinesTotal int
	// Price is nil when the catalog entry of the newer model lacks a price or a context
	// window: nothing is taken from its family.
	Price *NewerModelPrice
}

// NewerModelPrice is what the catalog says of the newer model itself.
type NewerModelPrice struct {
	InputPerM     float64
	OutputPerM    float64
	ContextWindow int
}

func catalogPrice(modelID string) *NewerModelPrice {
	_, spec, ok := ActiveModelCatalog().Model(CanonicalModelID(modelID))
	if !ok || spec.Pricing == nil || spec.ContextWindow == nil {
		return nil
	}
	return &NewerModelPrice{
		InputPerM: spec.Pricing.InputPerM, OutputPerM: spec.Pricing.OutputPerM,
		ContextWindow: spec.ContextWindow.Tokens,
	}
}

// HiddenNewerModel is an offer the owner turned down: that model at that level only.
type HiddenNewerModel struct {
	Tool     string
	Provider string
	Rank     int
	Model    string
}

// NewerModels lists the offers: for each {version} line below the max level, the newest
// model declared for its (tool, provider) when it is newer than the one serving that
// level. serving is what the machines give under the owner's choices, in the order a
// launch reads it: the first model of a level is the one compared, so a level the owner
// emptied or gave to another family offers nothing.
func NewerModels(serving []AvailableModel, insts []Installation, accounts []ToolAccount, hidden []HiddenNewerModel) []NewerModel {
	declared := declaredByMachine(insts, accounts)
	var out []NewerModel
	for _, line := range modelGrid {
		if !line.versioned || LevelOfRank(line.model.Rank) == MaxRank {
			continue
		}
		used, usedVersion, ok := line.servingVersion(serving)
		if !ok {
			continue
		}
		newest, ids := line.newestDeclared(declared, usedVersion)
		if newest == "" {
			continue
		}
		offer := NewerModel{
			Tool: line.model.Tool, Provider: line.model.Account, Rank: LevelOfRank(line.model.Rank),
			Model: newest, Used: used, ChoiceID: newest, Price: catalogPrice(newest),
		}
		if line.model.SettingsID != "" {
			offer.ChoiceID = newest + "-" + line.model.Effort
		}
		if slices.ContainsFunc(hidden, offer.hiddenBy) {
			continue
		}
		offer.Machines, offer.MachinesTotal = line.machines(declared, normalizeModelID(used), ids)
		out = append(out, offer)
	}
	return out
}

func (o NewerModel) hiddenBy(h HiddenNewerModel) bool {
	return h.Rank == o.Rank && strings.EqualFold(h.Tool, o.Tool) && strings.EqualFold(h.Provider, o.Provider) &&
		normalizeModelID(h.Model) == normalizeModelID(o.Model)
}

// servingVersion is the model of the line's family serving its level, and its version:
// ok is false when the first model serving that level is of another family or effort.
func (l modelLine) servingVersion(serving []AvailableModel) (string, []int, bool) {
	level := LevelOfRank(l.model.Rank)
	for _, m := range serving {
		if NormalizeToolAlias(m.Tool) != l.model.Tool || !strings.EqualFold(m.Account, l.model.Account) || !m.ServesRank(level) {
			continue
		}
		// Another effort of a model belongs to the line of that effort.
		if m.Effort != l.model.Effort {
			continue
		}
		match := l.full.FindStringSubmatch(normalizeModelID(m.ID))
		if match == nil {
			return "", nil, false
		}
		return m.ID, versionNumbers(match[1]), true
	}
	return "", nil, false
}

type machineModel struct {
	machineID      int64
	tool, provider string
	id             string
}

func declaredByMachine(insts []Installation, accounts []ToolAccount) []machineModel {
	providerOf := make(map[int64]string, len(accounts))
	for _, a := range accounts {
		providerOf[a.ID] = strings.ToLower(strings.TrimSpace(a.Provider))
	}
	var out []machineModel
	for _, inst := range insts {
		tool := NormalizeToolAlias(inst.Tool)
		add := func(provider string, list []declaredModel) {
			for _, m := range list {
				out = append(out, machineModel{machineID: inst.MachineID, tool: tool, provider: provider, id: m.id})
			}
		}
		if len(inst.Accounts) == 0 {
			add(InstallationProvider(inst, accounts), declaredModels(inst.Capabilities))
			continue
		}
		for _, ia := range inst.Accounts {
			add(providerOf[ia.ToolAccountID], declaredModelsFromArray(ia.Models))
		}
	}
	return out
}

// of reports whether a declaration is one of the line's tool and provider.
func (m machineModel) of(l modelLine) bool {
	return m.tool == l.model.Tool && (m.provider == "" || strings.EqualFold(m.provider, l.model.Account))
}

// newestDeclared is the newest declared model of the line's family above version, and
// the normalized ids of that very version. "" when none is newer.
func (l modelLine) newestDeclared(declared []machineModel, version []int) (string, map[string]bool) {
	newest, best := "", version
	ids := make(map[string]bool)
	for _, d := range declared {
		if !d.of(l) {
			continue
		}
		id := normalizeModelID(d.id)
		match := l.full.FindStringSubmatch(id)
		if match == nil {
			continue
		}
		v := versionNumbers(match[1])
		switch c := compareVersions(v, best); {
		case c > 0:
			newest, best = d.id, v
			ids = map[string]bool{id: true}
		case c == 0 && newest != "":
			ids[id] = true
			if d.id < newest {
				newest = d.id
			}
		}
	}
	return newest, ids
}

// machines counts those declaring a newer id, and those declaring it or the used one.
func (l modelLine) machines(declared []machineModel, used string, newer map[string]bool) (with, total int) {
	has, either := make(map[int64]bool), make(map[int64]bool)
	for _, d := range declared {
		if !d.of(l) {
			continue
		}
		id := normalizeModelID(d.id)
		if newer[id] {
			has[d.machineID] = true
			either[d.machineID] = true
		}
		if id == used {
			either[d.machineID] = true
		}
	}
	return len(has), len(either)
}

// chosenLineModel is the model a choice missing from the catalog stands for when a
// {version} line of its level covers it: it starts with that line's effort and settings,
// as the models the grid lists do. ok is false for any other choice.
func chosenLineModel(c LevelModelChoice, tool, provider string) (AvailableModel, bool) {
	chosen := strings.TrimSpace(c.ModelID)
	for _, l := range modelGrid {
		if !l.versioned || l.model.Tool != tool || !strings.EqualFold(l.model.Account, provider) || l.model.Rank != c.LevelRank {
			continue
		}
		id := chosen
		if l.model.SettingsID != "" {
			base, found := strings.CutSuffix(chosen, "-"+l.model.Effort)
			if !found {
				continue
			}
			id = base
		}
		if !l.full.MatchString(normalizeModelID(id)) {
			continue
		}
		m := l.model
		m.ID = id
		if m.SettingsID != "" {
			m.SettingsID = chosen
		}
		return m, true
	}
	return AvailableModel{}, false
}
