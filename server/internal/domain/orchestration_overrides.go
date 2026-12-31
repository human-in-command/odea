package domain

import (
	"sort"
	"strings"
	"time"
)

// Only the rank-0 rows of the legacy table are still read: they mark a model as not used automatically.
// Positive ranks were backfilled into the level choices by migration 000057 and are no longer read.

// Only Rank == 0 is still read: the model is not used automatically until a choice names it (#838).
type UserLevelOverride struct {
	OwnerUserID int64
	Tool        string
	Provider    string
	ModelID     string
	Rank        int
	UpdatedAt   time.Time
}

type LevelCandidate struct {
	Tool          string
	ModelID       string
	Provider      string
	ToolAccountID int64
	Rank          int
	DefaultRank   int
	ServesRanks   []int
	Filling       *float64
	Pace          *float64
	Saturated     bool
	Selected      bool
	Eligible      bool
	Overridden    bool
	Reason        string
}

func IsValidLevelRank(rank int) bool {
	_, ok := LevelRoles[rank]
	return ok
}

// Legacy rows may carry no provider or a bare model ID, and must still match.
func LegacyOverrideMatches(ov UserLevelOverride, tool, provider, modelID string) bool {
	return overrideMatchesModelForProvider(ov, tool, provider, modelID)
}

func overrideMatchesModelForProvider(ov UserLevelOverride, tool, provider, modelID string) bool {
	ovTool := strings.ToLower(NormalizeToolAlias(ov.Tool))
	mTool := strings.ToLower(NormalizeToolAlias(tool))
	if ovTool == "" || mTool == "" || ovTool != mTool {
		return false
	}
	ovProv := strings.ToLower(strings.TrimSpace(ov.Provider))
	mProv := strings.ToLower(strings.TrimSpace(provider))
	if ovProv != "" && mProv != "" && ovProv != mProv {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(ov.ModelID), strings.TrimSpace(modelID)) {
		return true
	}
	ovBare := BareModelID(ov.ModelID)
	mBare := BareModelID(modelID)
	return ovBare != "" && ovBare == mBare
}

// The choices and legacy rank-0 rows are applied here, so every reader gets the same served set (#838).
func (a Arbiter) EvaluateLevelCandidates(
	catalog []AvailableModel,
	choices []LevelModelChoice,
	legacy []UserLevelOverride,
	accounts map[string]QuotaAccount,
	rank int,
	choice *ArbitrationChoice,
	inCatalog func(tool, modelID string) bool,
) []LevelCandidate {
	var inModel func(AvailableModel) bool
	if inCatalog != nil {
		inModel = func(m AvailableModel) bool { return inCatalog(m.Tool, m.ID) }
	}
	return a.EvaluateLevelCandidatesWithCatalog(catalog, choices, legacy, accounts, rank, choice, inModel)
}

// Sibling subscriptions of one provider are judged independently for out_of_catalog.
func (a Arbiter) EvaluateLevelCandidatesWithCatalog(
	catalog []AvailableModel,
	choices []LevelModelChoice,
	legacy []UserLevelOverride,
	accounts map[string]QuotaAccount,
	rank int,
	choice *ArbitrationChoice,
	inCatalog func(AvailableModel) bool,
) []LevelCandidate {
	effective := ApplyLevelChoices(catalog, choices, legacy)

	type placed struct {
		LevelCandidate
		place LaunchPlace
		model AvailableModel
	}
	out := make([]placed, 0, len(effective))
	for _, m := range effective {
		named := choiceNamesModel(choices, m)
		disabled := legacyDisabled(legacy, m) && !named
		shown := m.ServesRank(rank) || (disabled && LevelsServedOf(m.Rank, m.UpToRank).Has(rank))
		if !shown {
			continue
		}
		it := levelEvalItem{model: m, defaultRank: m.Rank, overridden: named || legacyMatchesAny(legacy, m), disabled: disabled}
		cand := a.levelCandidateOf(it, accounts, choice, inCatalog)
		out = append(out, placed{cand, a.placeOfModel(it.model, accounts), it.model})
	}
	var eligible []AvailableModel
	for _, c := range out {
		if c.Eligible {
			eligible = append(eligible, c.model)
		}
	}
	winners := a.LevelWinners(eligible, accounts)
	kept, next := out[:0], 0
	for _, candidate := range out {
		if candidate.Eligible {
			won := servesLevel(winners[next], LevelOfRank(rank))
			next++
			if !won {
				continue
			}
		}
		kept = append(kept, candidate)
	}
	out = kept
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Selected != out[j].Selected {
			return out[i].Selected
		}
		if out[i].Eligible != out[j].Eligible {
			return out[i].Eligible
		}
		return out[i].Eligible && a.compareCandidates(out[i].model, out[j].model, out[i].place, out[j].place, rank, true) < 0
	})
	list := make([]LevelCandidate, 0, len(out))
	for _, c := range out {
		list = append(list, c.LevelCandidate)
	}
	return list
}

type levelEvalItem struct {
	model       AvailableModel
	defaultRank int
	overridden  bool
	disabled    bool
}

func (a Arbiter) levelCandidateOf(it levelEvalItem, accounts map[string]QuotaAccount, choice *ArbitrationChoice, inCatalog func(AvailableModel) bool) LevelCandidate {
	m := it.model
	sat := a.isSaturatedModel(m, accounts)
	cand := LevelCandidate{
		Tool:          m.Tool,
		ModelID:       m.LevelID(),
		Provider:      m.Account,
		ToolAccountID: m.ToolAccountID,
		Rank:          m.Rank,
		DefaultRank:   it.defaultRank,
		ServesRanks:   m.ServedLevels(),
		Filling:       a.fillingOfModel(m, accounts),
		Pace:          a.paceOfModel(m, accounts),
		Saturated:     sat,
		Overridden:    it.overridden,
	}
	switch {
	case it.disabled:
		cand.Reason = "disabled"
	case a.hasFlag(a.Suspended, m):
		cand.Reason = "suspended"
	case a.hasFlag(a.UnusableKey, m):
		cand.Reason = "key_unusable"
	case a.hasFlag(a.ManualOnly, m), a.hasFlag(a.BillsAtZero, m):
		cand.Reason = "manual_only"
	case a.localUnavailableOf(m) != "":
		cand.Reason = a.localUnavailableOf(m)
	case a.quotaPaused(m):
		cand.Reason = "quota_paused"
	case a.hasFlag(a.Unknown, m):
		cand.Reason = "unknown_filling"
	case a.hasFlag(a.Supervised, m):
		cand.Reason = "supervised"
	case a.zdrExcluded(m):
		cand.Reason = "zdr_excluded"
	case inCatalog != nil && !inCatalog(m):
		cand.Reason = "out_of_catalog"
	default:
		cand.Eligible = true
		sameSub := choice != nil && (choice.Model.DecisionKey() == m.DecisionKey() ||
			((m.ToolAccountID == 0 || choice.Model.ToolAccountID == 0) && strings.EqualFold(choice.Model.Account, m.Account)))
		if choice != nil &&
			strings.EqualFold(choice.Model.Tool, m.Tool) &&
			sameSub &&
			BareModelID(choice.Model.LevelID()) == BareModelID(m.LevelID()) {
			cand.Selected = true
			cand.Reason = "best_quota"
		} else if sat {
			cand.Reason = "saturated"
		} else {
			cand.Reason = "runner_up"
		}
	}
	return cand
}
