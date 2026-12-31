package domain

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"time"

	"odea/shared/toolcompat"
)

// The arbiter: candidate comparison, choice, fallback and compatibility.

// Arbitration engine tuning constants.
const (
	SaturationThreshold = 100.0
	ActiveBirthWindow   = 3 * time.Minute
	WarmSessionWindow   = 15 * time.Minute
	AccountRestMax      = 5
	AnthropicCaution    = 1.3
	DefaultCaution      = 1.0
	SubLevelNotch       = 1
	BasicRank           = 10
	StandardRank        = 20
	AdvancedRank        = 30
	ExpertRank          = 40
	MaxRank             = 50
	MaxArbitrableRank   = MaxRank
)

// CompatStatus values matching the installations.compat_status schema constraint.
const (
	CompatStatusSupported        = "supported"
	CompatStatusUntestedNewer    = "untested_newer"
	CompatStatusUnsupportedOlder = "unsupported_older"
	CompatStatusUnknown          = "unknown"
)

func (a Arbiter) scopesOf(m AvailableModel) []string {
	if len(m.Scopes) > 0 {
		return m.Scopes
	}
	return ScopesForModel(m.Tool, m.ID, m.Account)
}

func (a Arbiter) quotaAccountOf(m AvailableModel, accounts map[string]QuotaAccount) (QuotaAccount, bool) {
	if acc, ok := accounts[m.DecisionKey()]; ok {
		return acc, true
	}
	if m.ToolAccountID == 0 {
		if acc, ok := accounts[m.Account]; ok {
			return acc, true
		}
	}
	return QuotaAccount{}, false
}

func (a Arbiter) isSaturatedModel(m AvailableModel, accounts map[string]QuotaAccount) bool {
	acc, ok := a.quotaAccountOf(m, accounts)
	if !ok {
		return false
	}
	return acc.IsSaturatedFor(a.scopesOf(m))
}

func isNotchOf(m AvailableModel, rank int) bool {
	if m.LevelsServed.Computed() {
		// With the owner's choices applied, serving is decided by LevelsServed.
		return m.Rank > 0 && !m.ServesRank(rank) && LevelOfRank(m.Rank) == rank
	}
	return m.Rank > 0 && m.Rank != rank && LevelOfRank(m.Rank) == rank
}

func hasAllCapabilities(have, req map[string]bool) bool {
	for capName, needed := range req {
		if needed && !have[capName] {
			return false
		}
	}
	return true
}

func (a Arbiter) hasFlag(flags map[string]bool, m AvailableModel) bool {
	return hasQuotaFlag(flags, m, "")
}

func hasQuotaFlag(flags map[string]bool, m AvailableModel, quota string) bool {
	if flags[quotaFlagKey(m.DecisionKey(), quota)] {
		return true
	}
	if m.ToolAccountID > 0 && flags[quotaFlagKey(canonicalProvider(m.Account), quota)] {
		return true
	}
	return flags[quotaFlagKey(m.Account, quota)]
}

func (a Arbiter) quotaPaused(m AvailableModel) bool {
	return len(a.QuotaPaused) > 0 && slices.ContainsFunc(holdingQuotas(a.scopesOf(m)), func(q string) bool {
		return hasQuotaFlag(a.QuotaPaused, m, q)
	})
}

func (a Arbiter) localUnavailableOf(m AvailableModel) string {
	if r := a.LocalUnavailable[m.DecisionKey()]; r != "" {
		return r
	}
	if r := a.LocalUnavailable[canonicalProvider(m.Account)]; r != "" {
		return r
	}
	return a.LocalUnavailable[m.Account]
}

func (a Arbiter) zdrExcluded(m AvailableModel) bool {
	if !a.ZDROnly {
		return false
	}
	return !a.hasFlag(a.ZDRAllowed, m)
}

func (a Arbiter) keepsOut(m AvailableModel) bool {
	return a.hasFlag(a.Suspended, m) || a.hasFlag(a.UnusableKey, m) || a.hasFlag(a.ManualOnly, m) || a.hasFlag(a.BillsAtZero, m) || a.hasFlag(a.Unknown, m) ||
		a.hasFlag(a.Supervised, m) || a.zdrExcluded(m) || a.localUnavailableOf(m) != "" ||
		a.quotaPaused(m)
}

func (a Arbiter) tierOf(m AvailableModel) BillingTier {
	if t, ok := a.AccountTiers[m.DecisionKey()]; ok {
		return NormalizeBillingTier(t, "")
	}
	if t, ok := a.AccountTiers[canonicalProvider(m.Account)]; ok {
		return NormalizeBillingTier(t, "")
	}
	return BillingTierPaid
}

// compareCandidates orders two eligible candidates: non-saturated first, billing
// tier (local -> free -> paid), unread free by turn (#970), room before nearly
// full, native provider within a family, notch/pace/rank, then last launch per
// quota, subscription ID, declared quota order, and model identity.
func (a Arbiter) compareCandidates(mi, mj AvailableModel, pi, pj LaunchPlace, rank int, checkNotch bool) int {
	satI, satJ := boolToInt(pi.tier == tierFull), boolToInt(pj.tier == tierFull)
	if satI != satJ {
		return satI - satJ
	}
	ti, tj := a.tierOf(mi), a.tierOf(mj)
	if ri, rj := billingTierRank(ti), billingTierRank(tj); ri != rj {
		return ri - rj
	}
	if ti == BillingTierFree {
		// Within free: the ones without a reading first, each in turn — the one
		// launched least recently comes first, a never-launched one first of all
		// (#970); the ones with a reading follow, as before by the room left.
		ui, uj := boolToInt(pi.tier == tierUnread), boolToInt(pj.tier == tierUnread)
		if ui != uj {
			return uj - ui
		}
		if ui == 1 {
			if c := turnsBefore(a.lastLaunchOf(mi), a.lastLaunchOf(mj)); c != 0 {
				return c
			}
		}
	}
	if pi.tier != pj.tier {
		return pi.tier - pj.tier
	}
	// Within a family: native provider first.
	nati, natj := boolToInt(!IsNativeProvider(mi.Tool, mi.Account)), boolToInt(!IsNativeProvider(mj.Tool, mj.Account))
	if nati != natj {
		return nati - natj
	}
	if checkNotch {
		ni, nj := boolToInt(isNotchOf(mi, rank)), boolToInt(isNotchOf(mj, rank))
		if ni != nj {
			return ni - nj
		}
	} else {
		di, dj := rankDistance(mi, rank), rankDistance(mj, rank)
		if di != dj {
			return di - dj
		}
	}
	if c := pi.Compare(pj); c != 0 {
		return c
	}
	if diff := rankDistance(mi, rank) - rankDistance(mj, rank); diff != 0 {
		return diff
	}
	if diff := turnsBefore(a.lastLaunchOf(mi), a.lastLaunchOf(mj)); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(mi.ToolAccountID, mj.ToolAccountID); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(canonicalProvider(mi.Account), canonicalProvider(mj.Account)); diff != 0 {
		return diff
	}
	if diff := compareQuotaKeys(mi.Account, a.quotaKeyOf(mi), a.quotaKeyOf(mj)); diff != 0 {
		return diff
	}
	return cmp.Or(
		cmp.Compare(mi.Rank, mj.Rank),
		cmp.Compare(mi.LevelID(), mj.LevelID()),
		cmp.Compare(mi.ID, mj.ID),
		cmp.Compare(mi.Effort, mj.Effort),
	)
}

// turnsBefore orders two free candidates without a reading by their turn: the one
// launched least recently comes first, a never-launched one first of all.
func turnsBefore(i, j time.Time) int {
	switch {
	case i.Equal(j):
		return 0
	case i.IsZero():
		return -1
	case j.IsZero():
		return 1
	case i.Before(j):
		return -1
	default:
		return 1
	}
}

func (a Arbiter) lastLaunchOf(model AvailableModel) time.Time {
	key := model.DecisionKey()
	latest := a.LastLaunch[key]
	if quota := a.quotaKeyOf(model); quota != "" {
		if scoped := a.LastLaunch[quotaFlagKey(key, quota)]; scoped.After(latest) {
			latest = scoped
		}
	}
	return latest
}

func rankDistance(m AvailableModel, rank int) int {
	if m.ServesRank(rank) {
		return 0
	}
	return absInt(m.Rank - rank)
}

func (a Arbiter) eligible(models []AvailableModel, requiredCaps map[string]bool) []AvailableModel {
	var out []AvailableModel
	for _, m := range models {
		if !a.keepsOut(m) && hasAllCapabilities(m.Capabilities, requiredCaps) {
			out = append(out, m)
		}
	}
	return out
}

// Category returns the candidate models serving the requested rank, but those of the
// providers kept out.
func (a Arbiter) Category(models []AvailableModel, accounts map[string]QuotaAccount, rank int, requiredCaps map[string]bool) []AvailableModel {
	bottom := rank - a.RankTolerance
	top := rank + a.RankTolerance
	var out []AvailableModel
	for _, m := range a.LevelWinners(a.eligible(models, requiredCaps), accounts) {
		if m.Rank <= 0 {
			continue
		}
		// With the owner's choices applied, only ServesRank decides; the raw rank
		// window would resurrect a model a choice or a legacy row emptied.
		inRange := m.ServesRank(rank)
		if !m.LevelsServed.Computed() {
			inRange = inRange || (m.Rank >= bottom && m.Rank <= top)
		}
		if !inRange {
			continue
		}
		out = append(out, m)
	}
	return out
}

// Choose selects the best candidate model for the requested rank, ordering by: room left
// in the subscription, exact rank before sub-level notch, highest pace, closest rank.
func (a Arbiter) Choose(
	models []AvailableModel,
	accounts map[string]QuotaAccount,
	rank int,
	requiredCaps map[string]bool,
) *ArbitrationChoice {
	cat := a.Category(models, accounts, rank, requiredCaps)
	if len(cat) == 0 {
		return nil
	}
	sort.SliceStable(cat, func(i, j int) bool {
		mi, mj := cat[i], cat[j]
		pi, pj := a.placeOfModel(mi, accounts), a.placeOfModel(mj, accounts)
		return a.compareCandidates(mi, mj, pi, pj, rank, true) < 0
	})
	best := cat[0]
	return &ArbitrationChoice{
		Model:   best,
		Filling: a.fillingOfModel(best, accounts),
		Pace:    a.paceOfModel(best, accounts),
	}
}

// Fallback selects the best candidate outside the requested level when the level
// is saturated. The reserved level (rank 50) never falls back and is never used
// as a fallback for another level.
func (a Arbiter) Fallback(
	models []AvailableModel,
	accounts map[string]QuotaAccount,
	rank int,
	requiredCaps map[string]bool,
) *ArbitrationChoice {
	if rank == MaxRank {
		return nil
	}
	var neighbors []AvailableModel
	for _, m := range a.LevelWinners(a.eligible(models, requiredCaps), accounts) {
		if m.LevelsServed.Computed() && !m.ServesAny() {
			continue
		}
		lvl := LevelOfRank(m.Rank)
		if lvl == 0 || lvl == MaxRank || m.ServesRank(rank) {
			continue
		}
		neighbors = append(neighbors, m)
	}
	if len(neighbors) == 0 {
		return nil
	}
	sort.SliceStable(neighbors, func(i, j int) bool {
		mi, mj := neighbors[i], neighbors[j]
		pi, pj := a.placeOfModel(mi, accounts), a.placeOfModel(mj, accounts)
		return a.compareCandidates(mi, mj, pi, pj, rank, false) < 0
	})
	best := neighbors[0]
	return &ArbitrationChoice{
		Model:   best,
		Filling: a.fillingOfModel(best, accounts),
		Pace:    a.paceOfModel(best, accounts),
	}
}

// ResolveOfferModel maps a catalog key to a concrete model ID offered by a host,
// falling back by decreasing effort suffix when an exact match is absent.
// offeredEffortFallback tries, from the key's own effort suffix downward, a
// same-base offered model at a lower effort, then the bare base.
func offeredEffortFallback(keyN string, offeredIDs []string, norm func(string) string) string {
	tailOf := func(id string) string {
		tail := id
		if slash := strings.LastIndexByte(tail, '/'); slash >= 0 {
			tail = tail[slash+1:]
		}
		return norm(tail)
	}
	for idx, eff := range descendingEfforts {
		suffix := "-" + eff
		if !strings.HasSuffix(keyN, suffix) {
			continue
		}
		baseN := strings.TrimSuffix(keyN, suffix)
		for _, tryEff := range descendingEfforts[idx:] {
			want := baseN + "-" + tryEff
			for _, id := range offeredIDs {
				if tailOf(id) == want {
					return id
				}
			}
		}
		for _, id := range offeredIDs {
			if tailOf(id) == baseN {
				return id
			}
		}
	}
	return ""
}

func ResolveOfferModel(catalogKey string, offeredIDs []string) string {
	key := strings.ToLower(strings.TrimSpace(catalogKey))
	if key == "" || len(offeredIDs) == 0 {
		return ""
	}
	norm := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), ".", "-")
	}
	keyN := norm(key)
	for _, id := range offeredIDs {
		if norm(id) == keyN {
			return id
		}
	}
	for _, id := range offeredIDs {
		tail := id
		if idx := strings.LastIndexByte(tail, '/'); idx >= 0 {
			tail = tail[idx+1:]
		}
		if norm(tail) == keyN {
			return id
		}
	}
	// A host may put the vendor in the name itself: "zai-glm-5-3" offers "glm-5.3".
	for _, id := range offeredIDs {
		if norm(CanonicalModelID(id)) == keyN {
			return id
		}
	}
	if id := offeredEffortFallback(keyN, offeredIDs, norm); id != "" {
		return id
	}
	targetMed := keyN + "-medium"
	for _, id := range offeredIDs {
		if norm(id) == targetMed {
			return id
		}
	}
	prefix := keyN + "-"
	for _, id := range offeredIDs {
		if strings.HasPrefix(norm(id), prefix) {
			return id
		}
	}
	return ""
}

// EvaluateCompatStatus evaluates an observed CLI tool version against its
// declared tested SemVer range and maps the result to the schema enum.
func EvaluateCompatStatus(version, testedMin, testedMax string) string {
	status := toolcompat.Evaluate(version, toolcompat.VersionRange{
		Min: testedMin,
		Max: testedMax,
	})
	switch status {
	case toolcompat.StatusSupported:
		return CompatStatusSupported
	case toolcompat.StatusAboveMax:
		return CompatStatusUntestedNewer
	case toolcompat.StatusBelowMin:
		return CompatStatusUnsupportedOlder
	default:
		return CompatStatusUnknown
	}
}

func (a Arbiter) IsSaturatedModel(m AvailableModel, accounts map[string]QuotaAccount) bool {
	return a.isSaturatedModel(m, accounts)
}

// NoticeTrail reports whether recent activity on a threadless session falls
// within the post-warning wake-up window (or has no newer activity timestamp),
// meaning it should not reset the grace clock.
func NoticeTrail(lastActivity *time.Time, warnedAt time.Time, activeWindow time.Duration) bool {
	if activeWindow <= 0 {
		activeWindow = EndWithoutThreadActiveWindow
	}
	if lastActivity == nil {
		return true
	}
	return !lastActivity.After(warnedAt.Add(activeWindow))
}

// ArbitrationAuditEntry captures one automatic model arbitration decision
// persisted to arbitration_audit_log.
type ArbitrationAuditEntry struct {
	OwnerUserID     int64
	Kind            string
	RequestedLevel  string
	ChosenTool      string
	ChosenModel     string
	AccountProvider string
	Reason          string
	QuotaSnapshot   []byte
}
