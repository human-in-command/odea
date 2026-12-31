package toolaccounts

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	levelsPanelSpan = 7 * 24 * time.Hour
	levelsPanelStep = 2 * time.Hour
	// levelsPanelRows is read before the context filter; the panel shows fewer.
	levelsPanelRows = 40
)

type LevelsPanelChoice struct {
	Tool      string
	Model     string
	Effort    string
	Provider  string
	AccountID int64
	Rank      int
	QuotaKey  string
}

// LevelsPanelCandidate is one model of a level, and why it is or is not picked.
type LevelsPanelCandidate struct {
	domain.LevelCandidate
	Effort       string
	BillingTier  domain.BillingTier
	RetryAt      *time.Time
	RetryAttempt int
	RetryReason  string
	QuotaKey     string
	Sublimit     string
}

// LevelsPanelLevel is one cognitive level. Chosen is nil when nothing can serve
// it; Reason is that of the arbitration ("best_quota", "fallback",
// "saturated_best_quota").
type LevelsPanelLevel struct {
	Rank       int
	Chosen     *LevelsPanelChoice
	Reason     string
	Candidates []LevelsPanelCandidate
}

// LevelsPanelAccount is one subscription and how full it is. Order is its place
// when a model is picked, 0 when it is never picked.
type LevelsPanelAccount struct {
	// ID is the subscription's tool account ID.
	ID         int64
	Provider   string
	Properties domain.SubscriptionProperties
	Label      string
	Order      int
	State      string
	// BillingTier is the effective billing tier of the account ("local", "free",
	// "paid"): the tier the ordered automatic choice sees.
	BillingTier domain.BillingTier
	// Filling is nil without a reading.
	Filling *float64
	// Pace is the longest-window pace rounded to 2 decimals, nil without a reading.
	Pace *float64
	// Trend24h is nil without a measure 24 hours ago.
	Trend24h *float64
	// History holds one filling per step over the span, oldest first; nil where
	// nothing was measured yet.
	History      []*float64
	Used         *float64
	ResetsAt     *time.Time
	RetryAt      *time.Time
	RetryAttempt int
	RetryReason  string
}

// LevelsPanelNextLaunch is the subscription the next launch goes to, at the level of a
// launch that names none.
type LevelsPanelNextLaunch struct {
	Level     string
	Provider  string
	AccountID int64
	QuotaKey  string
}

type LevelsPanelView struct {
	// Slots holds one line per subscription, quota and level, sorted.
	Slots    []LevelsPanelSlot
	Levels   []LevelsPanelLevel
	Accounts []LevelsPanelAccount
	Launches []domain.LevelsPanelLaunch
	Handoffs []domain.LevelsPanelHandoff
	Sessions []domain.LevelsPanelSession
	// Choices are the owner's per-level model choices (#838); Overrides the
	// legacy rank-0 rows still read.
	Choices   []domain.LevelModelChoice
	Overrides []domain.UserLevelOverride
	Models    []LevelsPanelModel
	// NewerModels are declared and unused: the owner adopts or turns down each one.
	NewerModels []domain.NewerModel
	// NextLaunch is nil when nothing can be started.
	NextLaunch  *LevelsPanelNextLaunch
	EvaluatedAt time.Time
}

// GetLevelsPanel says what each level gives right now, with the very rule that
// arbitrates a launch (arbitrationBoard), and what it gave lately. A kind of project
// reads the levels and the next launch as a launch in such a project would.
func (s *Service) GetLevelsPanel(ctx context.Context, actor domain.Actor, kind domain.ProjectKind) (LevelsPanelView, error) {
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		return LevelsPanelView{}, domain.Forbidden(
			apiv3.CodeUIOnly,
			"The levels panel is reserved for human operators.",
			"Authenticate through the web interface.",
		)
	}
	byMachine, err := s.SpawnableInstallationsByOwner(ctx, actor.UserID)
	if err != nil {
		return LevelsPanelView{}, err
	}
	machineIDs := make([]int64, 0, len(byMachine))
	for id := range byMachine {
		machineIDs = append(machineIDs, id)
	}
	sort.Slice(machineIDs, func(i, j int) bool { return machineIDs[i] < machineIDs[j] })
	var installations []domain.Installation
	for _, id := range machineIDs {
		installations = append(installations, byMachine[id]...)
	}
	board, err := s.loadArbitrationBoard(ctx, actor.UserID, installations, false)
	if err != nil {
		return LevelsPanelView{}, domain.ReadFailed(err)
	}
	if len(installations) == 0 {
		// No tool to start: the catalog alone gives nothing.
		board.models = nil
	}

	boardFor := board.usualBoard
	if kind != "" {
		marked := board.forProject(installations, kind.Marks())
		boardFor = func(int) *arbitrationBoard { return marked }
	}

	view := LevelsPanelView{EvaluatedAt: board.now, Overrides: board.overrides, Choices: board.choices}
	for _, rank := range domain.AllLevelRanks {
		view.Levels = append(view.Levels, boardFor(rank).panelLevel(rank))
	}

	view.Models = board.panelModels(installations)
	if view.NewerModels, err = s.newerModels(ctx, actor.UserID, board, installations); err != nil {
		return LevelsPanelView{}, err
	}
	if next, _ := boardFor(domain.StandardRank).automaticPick(domain.StandardRank); next != nil {
		view.NextLaunch = &LevelsPanelNextLaunch{
			Level:     domain.LevelRoles[domain.StandardRank],
			Provider:  next.Model.Account,
			AccountID: next.Model.ToolAccountID,
			QuotaKey:  board.quotaPoolOf(next.Model.ToolAccountID, next.Model.Account, next.Model.Tool, next.Model.ID).QuotaKey,
		}
	}

	history, err := s.stores.LevelsPanel.ListQuotaHistorySince(ctx, actor.UserID, board.now.Add(-levelsPanelSpan))
	if err != nil {
		return LevelsPanelView{}, err
	}
	view.Accounts = board.panelAccounts(history)
	view.Slots = board.panelSlots(installations, view.Accounts, view.Models)
	if view.Launches, err = s.stores.LevelsPanel.ListRecentLaunches(ctx, actor.UserID, levelsPanelRows); err != nil {
		return LevelsPanelView{}, err
	}
	if view.Handoffs, err = s.stores.LevelsPanel.ListRecentHandoffs(ctx, actor.UserID, levelsPanelRows); err != nil {
		return LevelsPanelView{}, err
	}
	if view.Sessions, err = s.stores.LevelsPanel.ListOpenSessionModels(ctx, actor.UserID); err != nil {
		return LevelsPanelView{}, err
	}
	return view, nil
}

// usualBoard is the board the panel reads a level on: that of a launch tied to no project,
// which no supervised subscription serves by itself, unless it gives nothing. Most
// projects are closed to them: naming one would announce what rarely happens.
func (b *arbitrationBoard) usualBoard(rank int) *arbitrationBoard {
	noProject := *b
	noProject.arb = b.arb.ForProject(domain.ProjectMarks{NoProject: true}, b.toolAccounts)
	if selected, _ := noProject.pick(rank); selected == nil {
		return b
	}
	return &noProject
}

func (b *arbitrationBoard) panelLevel(rank int) LevelsPanelLevel {
	selected, reason := b.automaticPick(rank)
	out := LevelsPanelLevel{Rank: rank}
	// A fallback is a model of another level: none of this one's candidates won.
	won := selected
	if selected != nil {
		out.Reason = reason
		chosenRank := domain.LevelOfRank(selected.Model.Rank)
		if reason != "fallback" && selected.Model.ServesRank(rank) {
			chosenRank = rank
		}
		out.Chosen = &LevelsPanelChoice{
			Tool:      selected.Model.Tool,
			Model:     selected.Model.ID,
			Effort:    selected.Model.Effort,
			Provider:  selected.Model.Account,
			AccountID: selected.Model.ToolAccountID,
			Rank:      chosenRank,
			QuotaKey: b.quotaPoolOf(selected.Model.ToolAccountID, selected.Model.Account,
				selected.Model.Tool, selected.Model.ID).QuotaKey,
		}
		if reason == "fallback" {
			won = nil
		}
	}
	tiers := domain.BillingTiersOf(b.toolAccounts)
	caps := capabilitiesBySubscription(b.toolAccounts)
	for _, c := range b.candidates(rank, won) {
		c.Pace = roundedPace(c.Pace)
		subKey := domain.SubscriptionKey(c.ToolAccountID, c.Provider)
		tier := tiers[subKey]
		if tier == "" && c.ToolAccountID == 0 {
			tier = tiers[strings.ToLower(strings.TrimSpace(c.Provider))]
		}
		if tier == "" {
			tier = domain.BillingTierPaid
		}
		pool := b.quotaPoolOf(c.ToolAccountID, c.Provider, c.Tool, c.ModelID)
		cand := LevelsPanelCandidate{
			QuotaKey:       pool.QuotaKey,
			Sublimit:       pool.Sublimit,
			LevelCandidate: c,
			Effort:         b.catalogEffort(c.Tool, c.ModelID),
			BillingTier:    tier,
		}
		scopes := domain.ScopesForModel(c.Tool, c.ModelID, c.Provider)
		if bk := domain.ActiveAccountBackoff(caps[subKey], scopes, b.now); bk != nil {
			t := bk.Until
			cand.RetryAt = &t
			cand.RetryAttempt = bk.N
			cand.RetryReason = bk.Reason
		}
		out.Candidates = append(out.Candidates, cand)
	}
	return out
}

func capabilitiesBySubscription(accounts []domain.ToolAccount) map[string][]byte {
	out := make(map[string][]byte)
	countByProv := make(map[string]int)
	for _, acc := range accounts {
		if prov := strings.ToLower(strings.TrimSpace(acc.Provider)); prov != "" {
			countByProv[prov]++
		}
	}
	for _, acc := range accounts {
		out[domain.SubscriptionKey(acc.ID, acc.Provider)] = domain.PauseCapabilities(acc)
		prov := strings.ToLower(strings.TrimSpace(acc.Provider))
		if prov != "" && countByProv[prov] == 1 {
			out[prov] = domain.PauseCapabilities(acc)
		}
	}
	return out
}

// catalogEffort is the reasoning effort a level candidate is started with, ""
// when the catalog sets none.
func (b *arbitrationBoard) catalogEffort(tool, levelID string) string {
	for _, m := range b.catalog {
		if strings.EqualFold(m.Tool, tool) && strings.EqualFold(m.LevelID(), levelID) {
			return m.Effort
		}
	}
	return ""
}

func flagForAccount(flags map[string]bool, acc domain.ToolAccount) bool {
	if flags[domain.SubscriptionKey(acc.ID, acc.Provider)] {
		return true
	}
	return flags[strings.ToLower(strings.TrimSpace(acc.Provider))] || flags[acc.Provider]
}

func (b *arbitrationBoard) placeKeyFor(acc domain.ToolAccount) string {
	subKey := domain.SubscriptionKey(acc.ID, acc.Provider)
	if _, ok := b.accounts[subKey]; ok {
		return subKey
	}
	if acc.ID == 0 || !b.hasSubscriptionBoard() {
		return acc.Provider
	}
	return subKey
}

func (b *arbitrationBoard) quotasFor(acc domain.ToolAccount) []domain.QuotaWindow {
	subKey := domain.SubscriptionKey(acc.ID, acc.Provider)
	if wins, ok := b.quotasByKey[subKey]; ok {
		return wins
	}
	if len(b.quotasByKey) == 0 {
		return b.quotasByProv[acc.Provider]
	}
	return nil
}

type rankedPanelAccount struct {
	LevelsPanelAccount
	place domain.LaunchPlace
}

// panelAccounts lists the subscriptions arbitration can pick, the next one
// first, then those the human took out of it.
func (b *arbitrationBoard) panelAccounts(history []domain.QuotaWindow) []LevelsPanelAccount {
	measuresByAcc := make(map[int64][]domain.QuotaWindow)
	for _, q := range history {
		measuresByAcc[q.ToolAccountID] = append(measuresByAcc[q.ToolAccountID], q)
	}
	arbitrableSub, arbitrableProv := b.arbitrableSubscriptions()

	var rows []rankedPanelAccount
	seenID := make(map[int64]bool, len(b.toolAccounts))
	seenProv := make(map[string]bool)
	for _, acc := range b.toolAccounts {
		if !markAccountSeen(acc, seenID, seenProv) || flagForAccount(b.arb.Unknown, acc) {
			continue
		}
		state, ok := b.panelAccountState(acc, arbitrableSub, arbitrableProv)
		if !ok {
			continue
		}
		rows = append(rows, b.buildPanelAccountRow(acc, state, measuresByAcc[acc.ID]))
	}

	sort.SliceStable(rows, func(i, j int) bool {
		ai, aj := rows[i].State == "active", rows[j].State == "active"
		if ai != aj {
			return ai
		}
		return rows[i].place.Compare(rows[j].place) < 0
	})
	out := make([]LevelsPanelAccount, 0, len(rows))
	for i, row := range rows {
		if row.State == "active" {
			row.Order = i + 1
		}
		out = append(out, row.LevelsPanelAccount)
	}
	return out
}

func (b *arbitrationBoard) arbitrableSubscriptions() (map[string]bool, map[string]bool) {
	bySub := make(map[string]bool)
	byProv := make(map[string]bool)
	for _, m := range b.models {
		if m.ToolAccountID > 0 {
			bySub[domain.SubscriptionKey(m.ToolAccountID, m.Account)] = true
		} else {
			byProv[strings.ToLower(strings.TrimSpace(m.Account))] = true
		}
	}
	return bySub, byProv
}

func markAccountSeen(acc domain.ToolAccount, seenID map[int64]bool, seenProv map[string]bool) bool {
	if acc.ID > 0 {
		if seenID[acc.ID] {
			return false
		}
		seenID[acc.ID] = true
		return true
	}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	if seenProv[prov] {
		return false
	}
	seenProv[prov] = true
	return true
}

func (b *arbitrationBoard) panelAccountState(acc domain.ToolAccount, arbitrableSub, arbitrableProv map[string]bool) (string, bool) {
	if flagForAccount(b.arb.Suspended, acc) {
		return "suspended", true
	}
	if flagForAccount(b.arb.ManualOnly, acc) || domain.BillsAtZero(acc) {
		return "manual_only", true
	}
	subKey := domain.SubscriptionKey(acc.ID, acc.Provider)
	provKey := strings.ToLower(strings.TrimSpace(acc.Provider))
	if !arbitrableSub[subKey] && !arbitrableProv[provKey] {
		return "", false
	}
	return "active", true
}

func (b *arbitrationBoard) buildPanelAccountRow(
	acc domain.ToolAccount,
	state string,
	measures []domain.QuotaWindow,
) rankedPanelAccount {
	placeKey := b.placeKeyFor(acc)
	scopes := b.panelScopes(acc, placeKey)
	qa := b.accounts[placeKey]
	row := rankedPanelAccount{
		LevelsPanelAccount: LevelsPanelAccount{
			ID:          acc.ID,
			Provider:    acc.Provider,
			Label:       acc.Label,
			State:       state,
			BillingTier: domain.EffectiveAccountBillingTier(acc),
			Properties:  domain.PropertiesOf(acc, b.quotasFor(acc), b.now),
			Filling:     shownFilling(qa.FillingFor(scopes)),
			Pace:        shownPace(qa.PaceFor(scopes)),
			History:     fillingHistory(acc.Provider, scopes, measures, b.now),
		},
		place: b.arb.PlaceOf(placeKey, scopes, b.accounts),
	}
	row.Used, row.ResetsAt = longestWindow(b.quotasFor(acc), scopes, b.now)
	if bk := domain.ActiveAccountBackoff(domain.PauseCapabilities(acc), scopes, b.now); bk != nil {
		t := bk.Until
		row.RetryAt = &t
		row.RetryAttempt = bk.N
		row.RetryReason = bk.Reason
	}
	if n := len(row.History) - 1 - int(24*time.Hour/levelsPanelStep); n >= 0 && row.History[n] != nil && row.Filling != nil {
		d := round1(*row.Filling - *row.History[n])
		row.Trend24h = &d
	}
	return row
}

// panelScopes are the quota scopes of the model that places a subscription best,
// outside the reserved max level: those its line shows.
func (b *arbitrationBoard) panelScopes(acc domain.ToolAccount, placeKey string) []string {
	var best []string
	var bestPlace domain.LaunchPlace
	for _, m := range domain.ApplyLevelChoices(domain.ExpandLocalGridModels(b.catalog, b.toolAccounts), b.choices, b.overrides) {
		lvl := domain.LevelOfRank(m.Rank)
		if lvl == 0 || lvl == domain.MaxRank {
			continue
		}
		if acc.ID > 0 && m.ToolAccountID > 0 {
			if m.ToolAccountID != acc.ID {
				continue
			}
		} else if !strings.EqualFold(m.Account, acc.Provider) {
			continue
		}
		scopes := domain.ScopesForModel(m.Tool, m.ID, m.Account)
		if p := b.arb.PlaceOf(placeKey, scopes, b.accounts); best == nil || p.Compare(bestPlace) < 0 {
			best, bestPlace = scopes, p
		}
	}
	if best == nil {
		return []string{""}
	}
	return best
}

// fillingHistory replays how full a provider was over the panel's span, from its
// quota measures (oldest first): at each step, the last measure of each window, unless
// it was reset since.
func fillingHistory(provider string, scopes []string, measures []domain.QuotaWindow, now time.Time) []*float64 {
	steps := int(levelsPanelSpan / levelsPanelStep)
	out := make([]*float64, steps+1)
	type key struct{ scope, window string }
	last := make(map[key]domain.QuotaWindow)
	next := 0
	for i := range out {
		at := now.Add(-levelsPanelSpan + time.Duration(i)*levelsPanelStep)
		for next < len(measures) && !measures[next].MeasuredAt.After(at) {
			q := measures[next]
			last[key{q.Scope, q.WindowName}] = q
			next++
		}
		windows := make([]domain.QuotaWindow, 0, len(last))
		for _, q := range last {
			windows = append(windows, q)
		}
		out[i] = shownFilling(BuildQuotaAccount(provider, windows, at).FillingFor(scopes))
	}
	return out
}

// longestWindow is the usage and reset of the longest quota window in scopes
// (week, else billing cycle, else any), nil once that window was reset.
func longestWindow(windows []domain.QuotaWindow, scopes []string, now time.Time) (*float64, *time.Time) {
	wanted := make(map[string]bool, len(scopes))
	for _, sc := range scopes {
		wanted[sc] = true
	}
	weight := func(w domain.QuotaWindow) int {
		switch w.WindowName {
		case "week":
			return 2
		case "cycle":
			return 1
		}
		return 0
	}
	var best *domain.QuotaWindow
	for i := range windows {
		w := &windows[i]
		if w.Utilization == nil || !wanted[strings.ToLower(strings.TrimSpace(w.Scope))] {
			continue
		}
		if best == nil || weight(*w) > weight(*best) ||
			(weight(*w) == weight(*best) && *w.Utilization > *best.Utilization) {
			best = w
		}
	}
	if best == nil || (best.ResetsAt != nil && !best.ResetsAt.After(now)) {
		return nil, nil
	}
	return best.Utilization, best.ResetsAt
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
