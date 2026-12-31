package domain

import (
	"slices"
	"sort"
	"strings"
)

// Per-level model choices (#838): one choice per level of a (tool, provider), never one rank per model.
// A chosen model keeps serving its catalog default levels; an untouched level keeps the default behavior.

// Bit 62 is the computed marker: zero means not computed yet (ServesRank falls back to Rank/UpToRank), and only the marker means computed and serving nothing.
// The marker never collides with a rank bit: ranks are 10..MaxRank, bits 0..40.
type LevelsServed uint64

const levelsComputed LevelsServed = 1 << 62

func (s *LevelsServed) MarkComputed() { *s |= levelsComputed }

func (s LevelsServed) Computed() bool { return s&levelsComputed != 0 }

func (s *LevelsServed) Set(rank int) {
	if rank >= 10 && rank <= MaxRank {
		*s |= 1 << (rank - 10)
	}
}

func (s *LevelsServed) Clear(rank int) {
	if rank >= 10 && rank <= MaxRank {
		*s &^= 1 << (rank - 10)
	}
}

func ranksOfLevel(level int) []int {
	var out []int
	for r := 10; r <= MaxRank; r++ {
		if LevelOfRank(r) == level {
			out = append(out, r)
		}
	}
	return out
}

// A choice addresses a level: its notch is set too, else the level still shows as served.
func (s *LevelsServed) SetLevel(level int) {
	for _, r := range ranksOfLevel(level) {
		s.Set(r)
	}
}

func (s *LevelsServed) ClearLevel(level int) {
	for _, r := range ranksOfLevel(level) {
		s.Clear(r)
	}
}

func (s LevelsServed) Has(rank int) bool {
	return rank >= 10 && rank <= MaxRank && s&(1<<(rank-10)) != 0
}

func (s LevelsServed) Ranks() []int {
	var out []int
	for r := 10; r <= MaxRank; r++ {
		if s.Has(r) {
			out = append(out, r)
		}
	}
	return out
}

func LevelsServedOf(rank, upToRank int) LevelsServed {
	if rank <= 0 {
		return 0
	}
	base := LevelOfRank(rank)
	if base <= 0 {
		return 0
	}
	var s LevelsServed
	s.Set(base)
	if upToRank > base && upToRank < MaxRank {
		for r := base + 1; r <= upToRank; r++ {
			s.Set(r)
		}
	}
	return s
}

// ModelID ” means no model at this level; no choice at all means Odea's default.
// Provider ” is the wildcard for every provider of the tool; an exact provider wins over it.
type LevelModelChoice struct {
	Tool      string
	Provider  string
	QuotaKey  string
	Default   bool
	LevelRank int
	ModelID   string
}

func choiceMatchesModel(c LevelModelChoice, m AvailableModel) bool {
	cTool := strings.ToLower(NormalizeToolAlias(c.Tool))
	mTool := strings.ToLower(NormalizeToolAlias(m.Tool))
	if cTool == "" || mTool == "" || cTool != mTool {
		return false
	}
	cProv := strings.ToLower(strings.TrimSpace(c.Provider))
	mProv := strings.ToLower(strings.TrimSpace(m.Account))
	if cProv != "" && mProv != "" && cProv != mProv {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(c.ModelID), m.LevelID()) {
		return true
	}
	cBare, mBare := BareModelID(c.ModelID), BareModelID(m.LevelID())
	return cBare != "" && cBare == mBare
}

func levelChoicesFor(choices []LevelModelChoice, tool, provider string) (exact, wild map[int]string) {
	prov := strings.ToLower(strings.TrimSpace(provider))
	exact = map[int]string{}
	wild = map[int]string{}
	for _, c := range choices {
		if !strings.EqualFold(strings.ToLower(NormalizeToolAlias(c.Tool)), strings.ToLower(NormalizeToolAlias(tool))) {
			continue
		}
		cProv := strings.ToLower(strings.TrimSpace(c.Provider))
		if c.LevelRank < 10 || c.LevelRank > MaxRank {
			continue
		}
		if cProv == prov && prov != "" {
			exact[c.LevelRank] = strings.TrimSpace(c.ModelID)
		} else if cProv == "" {
			wild[c.LevelRank] = strings.TrimSpace(c.ModelID)
		}
	}
	return exact, wild
}

func providerOffersModel(models []AvailableModel, tool, provider, modelID string) bool {
	tool = strings.ToLower(NormalizeToolAlias(tool))
	provider = strings.ToLower(strings.TrimSpace(provider))
	for _, m := range models {
		if strings.ToLower(NormalizeToolAlias(m.Tool)) != tool {
			continue
		}
		if strings.ToLower(strings.TrimSpace(m.Account)) != provider {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(modelID), m.LevelID()) {
			return true
		}
		if b, mb := BareModelID(modelID), BareModelID(m.LevelID()); b != "" && b == mb {
			return true
		}
	}
	// A named-model resolution runs on a one-entry catalog, so the grid is consulted to know whether this provider offers the model.
	if entry, ok := gridLineForProvider(tool, provider, modelID, ""); ok &&
		strings.ToLower(strings.TrimSpace(entry.Account)) == provider {
		return true
	}
	return false
}

// The whole level band is set or cleared (canonical rank and notch), never the rank bit alone.
func applyLevelChoice(served *LevelsServed, choices []LevelModelChoice, m AvailableModel, rank int, modelID string) {
	switch {
	case modelID == "":
		served.ClearLevel(rank)
	case choiceModelMatchesID(choices, m, rank, modelID):
		served.SetLevel(rank)
	default:
		served.ClearLevel(rank)
	}
}

// A legacy rank-0 row is never written again, but it is still read.
func legacyDisabled(legacy []UserLevelOverride, m AvailableModel) bool {
	for i := range legacy {
		if legacy[i].Rank == 0 && overrideMatchesModelForProvider(legacy[i], m.Tool, m.Account, m.LevelID()) {
			return true
		}
	}
	return false
}

func choiceNamesModel(choices []LevelModelChoice, model AvailableModel) bool {
	for _, c := range choicesForModel(choices, model) {
		if c.ModelID != "" && choiceMatchesModel(c, model) {
			return true
		}
	}
	return false
}

func ApplyLevelChoices(models []AvailableModel, choices []LevelModelChoice, legacy []UserLevelOverride) []AvailableModel {
	out := make([]AvailableModel, 0, len(models)+len(choices))
	matched := matchedChoices(models, choices)
	for _, m := range models {
		out = append(out, applyChoicesToModel(models, choices, legacy, m))
	}
	for _, m := range materializeUnmatchedChoices(choices, matched) {
		out = insertAfterItsLevel(out, m)
	}
	return out
}

// A chosen model with an effort takes the grid place of the model it replaces, so ties break as before.
// Any other chosen model goes last.
func insertAfterItsLevel(models []AvailableModel, m AvailableModel) []AvailableModel {
	if m.Effort != "" {
		for i := len(models) - 1; i >= 0; i-- {
			o := models[i]
			if o.Tool == m.Tool && o.Account == m.Account && o.Rank == m.Rank {
				return slices.Insert(models, i+1, m)
			}
		}
	}
	return append(models, m)
}

func matchedChoices(models []AvailableModel, choices []LevelModelChoice) []bool {
	matched := make([]bool, len(choices))
	for i, c := range choices {
		if c.ModelID == "" {
			continue
		}
		for _, m := range models {
			if choiceMatchesModel(c, m) {
				matched[i] = true
				break
			}
		}
	}
	return matched
}

// Rank keeps the catalog value: the max guardrail reads it.
func applyChoicesToModel(models []AvailableModel, choices []LevelModelChoice, legacy []UserLevelOverride, m AvailableModel) AvailableModel {
	if legacyDisabled(legacy, m) && !choiceNamesModel(choices, m) {
		m.LevelsServed = levelsComputed
		return m
	}
	choices = choicesForModel(choices, m)
	served := LevelsServedOf(m.Rank, m.UpToRank)
	var inherited LevelsServed
	if m.GridTool != "" && m.LevelsServed.Computed() {
		served, inherited = m.LevelsServed, m.ChosenLevels
	}
	exact, wild := levelChoicesFor(choices, m.Tool, m.Account)
	for rank, modelID := range exact {
		applyLevelChoice(&served, choices, m, rank, modelID)
	}
	for rank, modelID := range wild {
		if modelID != "" && !providerOffersModel(models, m.Tool, m.Account, modelID) {
			continue
		}
		applyLevelChoice(&served, choices, m, rank, modelID)
	}
	served.MarkComputed()
	m.LevelsServed, m.ChosenLevels = served, chosenAmong(served, choices, m)|inherited&served
	return m
}

func chosenAmong(served LevelsServed, choices []LevelModelChoice, model AvailableModel) (chosen LevelsServed) {
	for _, choice := range choices {
		if choice.ModelID != "" && choiceMatchesModel(choice, model) {
			chosen.SetLevel(choice.LevelRank)
		}
	}
	return chosen & served
}

func materializeUnmatchedChoices(choices []LevelModelChoice, matched []bool) []AvailableModel {
	var out []AvailableModel
	for i, c := range choices {
		if matched[i] || c.ModelID == "" {
			continue
		}
		effective, shown := effectiveChoice(choices, c)
		if !shown {
			continue
		}
		normTool := NormalizeToolAlias(c.Tool)
		prov := strings.ToLower(strings.TrimSpace(c.Provider))
		if prov == "" {
			prov = ProviderOfTool(normTool)
		}
		if normTool == "" || prov == "" {
			continue
		}
		served := servedLevelsOfChoice(effective, c)
		served.MarkComputed()
		ranks := served.Ranks()
		base := 0
		if len(ranks) > 0 {
			base = ranks[0]
		}
		m, ok := chosenLineModel(c, normTool, prov)
		if !ok {
			m = AvailableModel{ID: strings.TrimSpace(c.ModelID), Account: prov, Tool: normTool}
		}
		m.Rank, m.LevelsServed, m.ChosenLevels = base, served, served
		out = append(out, m)
	}
	return out
}

func servedLevelsOfChoice(choices []LevelModelChoice, c LevelModelChoice) (served LevelsServed) {
	for _, cc := range choices {
		if strings.EqualFold(strings.TrimSpace(cc.ModelID), strings.TrimSpace(c.ModelID)) &&
			strings.EqualFold(strings.ToLower(NormalizeToolAlias(cc.Tool)), strings.ToLower(NormalizeToolAlias(c.Tool))) &&
			strings.EqualFold(strings.ToLower(strings.TrimSpace(cc.Provider)), strings.ToLower(strings.TrimSpace(c.Provider))) {
			served.SetLevel(cc.LevelRank)
		}
	}
	return served
}

func choiceModelMatchesID(choices []LevelModelChoice, m AvailableModel, rank int, modelID string) bool {
	for _, c := range choices {
		if c.LevelRank != rank || strings.TrimSpace(c.ModelID) != modelID {
			continue
		}
		if choiceMatchesModel(c, m) {
			return true
		}
	}
	return false
}

// It starts from the catalog rank: m.Rank is never rewritten by choices, so 'no model' at max cannot lift the guard (#838).
// A model whose catalog base level is max stays at max, even when chosen for a lower level.
func MaxGuardRank(m AvailableModel, requestedRank int) int {
	if LevelOfRank(m.Rank) == MaxRank {
		return MaxRank
	}
	if requestedRank == MaxRank && m.ServesRank(MaxRank) {
		return MaxRank
	}
	return LevelOfRank(m.Rank)
}

func ServedLevelIDs(models []AvailableModel, rank int) []string {
	var out []string
	for _, m := range models {
		if m.ServesRank(rank) {
			out = append(out, m.LevelID())
		}
	}
	sort.Strings(out)
	return out
}

func (m AvailableModel) ServedLevels() []int {
	seen := map[int]bool{}
	var out []int
	for _, r := range m.ServedRanks() {
		lvl := LevelOfRank(r)
		if lvl > 0 && !seen[lvl] {
			seen[lvl] = true
			out = append(out, lvl)
		}
	}
	sort.Ints(out)
	return out
}

func (m AvailableModel) ServesAny() bool {
	if m.LevelsServed.Computed() {
		return len(m.LevelsServed.Ranks()) > 0
	}
	return LevelOfRank(m.Rank) != 0
}

func (m AvailableModel) ServedRanks() []int {
	if m.LevelsServed.Computed() {
		return m.LevelsServed.Ranks()
	}
	return LevelsServedOf(m.Rank, m.UpToRank).Ranks()
}

func legacyMatchesAny(legacy []UserLevelOverride, m AvailableModel) bool {
	for i := range legacy {
		if overrideMatchesModelForProvider(legacy[i], m.Tool, m.Account, m.LevelID()) {
			return true
		}
	}
	return false
}

func HighestChosenLevel(choices []LevelModelChoice, model AvailableModel) int {
	best := 0
	for _, c := range choicesForModel(choices, model) {
		if c.ModelID == "" || c.LevelRank <= best {
			continue
		}
		if choiceMatchesModel(c, model) {
			best = c.LevelRank
		}
	}
	return best
}

func NamedModelEntry(tool, modelID, effort string) (AvailableModel, bool) {
	return gridLine(NormalizeToolAlias(tool), modelID, effort)
}

func namedEntryOrBare(tool, modelID, effort, provider string) AvailableModel {
	provider = strings.ToLower(strings.TrimSpace(provider))
	var entry AvailableModel
	var ok bool
	if provider != "" {
		entry, ok = gridLineForProvider(tool, provider, modelID, effort)
	} else {
		entry, ok = NamedModelEntry(tool, modelID, effort)
	}
	if ok {
		if provider != "" && entry.Account == "" {
			entry.Account = provider
		}
		return entry
	}
	return AvailableModel{
		ID:      strings.TrimSpace(modelID),
		Tool:    NormalizeToolAlias(tool),
		Account: provider,
	}
}

func NamedModelServedLevels(tool, modelID, effort, provider string, choices []LevelModelChoice, legacy []UserLevelOverride) LevelsServed {
	entry := namedEntryOrBare(tool, modelID, effort, provider)
	out := ApplyLevelChoices([]AvailableModel{entry}, choices, legacy)
	if len(out) == 0 {
		return 0
	}
	return out[0].LevelsServed
}

func NamedModelDisabled(tool, modelID, effort, provider string, choices []LevelModelChoice, legacy []UserLevelOverride) bool {
	entry := namedEntryOrBare(tool, modelID, effort, provider)
	return legacyDisabled(legacy, entry) && !choiceNamesModel(choices, entry)
}
