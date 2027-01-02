package toolaccounts

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
)

// arbitrationBoard holds all that decides which model serves a level at one
// moment: a launch picks from it, and the levels panel shows it.
type arbitrationBoard struct {
	levels       domain.SeatLevels
	now          time.Time
	toolAccounts []domain.ToolAccount
	// choices are the owner's per-level model choices (#838); overrides the
	// legacy rank-0 rows still read from user_level_overrides.
	choices      []domain.LevelModelChoice
	overrides    []domain.UserLevelOverride
	quotasByProv map[string][]domain.QuotaWindow
	quotasByKey  map[string][]domain.QuotaWindow
	accounts     map[string]domain.QuotaAccount
	arb          domain.Arbiter
	// catalog is every model the grid ranks here, models those a launch may take.
	catalog []domain.AvailableModel
	models  []domain.AvailableModel
	// waitsForCredit: a launch refuses rather than take a subscription with no credit left.
	waitsForCredit bool
}

func (s *Service) loadArbitrationBoard(ctx context.Context, ownerUserID int64, installations []domain.Installation, _ bool) (*arbitrationBoard, error) {
	return s.loadArbitrationBoardWithAccounts(ctx, ownerUserID, installations, nil)
}

// pick returns the model that serves a level, and why: "best_quota",
// "fallback" (a model of another level) or "saturated_best_quota".
func (b *arbitrationBoard) pick(rank int) (*domain.ArbitrationChoice, string) {
	if b.levels.IsBounded() {
		return b.pickWithin(rank)
	}
	choice := b.arb.Choose(b.models, b.accounts, rank, nil)
	saturated := func(m domain.AvailableModel) bool {
		return b.arb.IsSaturatedModel(m, b.accounts)
	}
	if choice != nil && !saturated(choice.Model) {
		return choice, "best_quota"
	}
	if fb := b.arb.Fallback(b.models, b.accounts, rank, nil); fb != nil && (choice == nil || !saturated(fb.Model)) {
		// A saturated model of another level would be no better than the saturated
		// one of the level asked for.
		fb.Unavailable = domain.LevelUnavailableReason(b.candidates(rank, nil))
		return fb, "fallback"
	}
	if choice != nil {
		choice.Saturated = true
		choice.SaturatedReason = domain.LevelUnavailableReason(b.candidates(rank, nil))
		return choice, "saturated_best_quota"
	}
	return nil, "best_quota"
}

func (b *arbitrationBoard) pickWithin(rank int) (*domain.ArbitrationChoice, string) {
	var full *domain.ArbitrationChoice
	for _, allowed := range b.levels.RanksNear(rank) {
		choice := b.arb.Choose(b.models, b.accounts, allowed, nil)
		switch {
		case choice == nil:
		case b.arb.IsSaturatedModel(choice.Model, b.accounts):
			full = cmp.Or(full, choice)
		case allowed == rank:
			return choice, "best_quota"
		default:
			choice.Unavailable = domain.LevelUnavailableReason(b.candidates(rank, nil))
			return choice, "fallback"
		}
	}
	if full != nil {
		full.Saturated, full.SaturatedReason = true, domain.LevelUnavailableReason(b.candidates(rank, nil))
		return full, "saturated_best_quota"
	}
	return nil, "best_quota"
}

func (b *arbitrationBoard) forProject(installations []domain.Installation, project domain.ProjectMarks) *arbitrationBoard {
	out := *b
	if project.ClientZDR || project.NoSupervised {
		usable := domain.WithoutSuspendedInstallations(installations, b.toolAccounts)
		usable = domain.InstallationsForProject(usable, b.toolAccounts, project)
		out.models = domain.ModelsOffered(b.models, usable, b.toolAccounts, project, project.ClientZDR)
	}
	out.arb = b.arb.ForProject(project, b.toolAccounts)
	out.waitsForCredit = project.ClientZDR
	return &out
}

func (b *arbitrationBoard) spentCredit(m domain.AvailableModel) *domain.QuotaWindow {
	wins, ok := b.quotasByKey[m.DecisionKey()]
	if !ok && m.ToolAccountID == 0 {
		wins = b.quotasByProv[m.Account]
	}
	return domain.CreditExhausted(wins, domain.ScopesForModel(m.Tool, m.ID, m.Account), b.now)
}

// automaticPick is what a launch that names no tool takes: pick, or nothing when the
// launch would wait for credit.
func (b *arbitrationBoard) automaticPick(rank int) (*domain.ArbitrationChoice, string) {
	choice, reason := b.pick(rank)
	if choice != nil && b.waitsForCredit && b.spentCredit(choice.Model) != nil {
		return nil, ""
	}
	return choice, reason
}

func (b *arbitrationBoard) candidates(rank int, choice *domain.ArbitrationChoice) []domain.LevelCandidate {
	catalog := b.catalog
	if b.hasSubscriptionBoard() {
		catalog = domain.ExpandCatalogForAccounts(catalog, b.toolAccounts)
	}
	return b.arb.EvaluateLevelCandidatesWithCatalog(
		catalog, b.choices, b.overrides, b.accounts, rank, choice,
		func(m domain.AvailableModel) bool { return offersModelForCandidate(b.models, m) },
	)
}

func (b *arbitrationBoard) hasSubscriptionBoard() bool {
	if len(b.quotasByKey) > 0 {
		return true
	}
	for k := range b.accounts {
		if strings.HasPrefix(k, "account:") {
			return true
		}
	}
	for _, m := range b.models {
		if m.ToolAccountID > 0 {
			return true
		}
	}
	return false
}

func (s *Service) ArbitrateForRank(ctx context.Context, ownerUserID int64, rank int, installations []domain.Installation, project domain.ProjectMarks, kind string, exclude []domain.TriedAttempt) (*domain.ArbitrationChoice, error) {
	var board *arbitrationBoard
	var err error
	if len(exclude) > 0 {
		board, err = s.boardExcludingTried(ctx, ownerUserID, installations, exclude)
	} else {
		board, err = s.loadArbitrationBoard(ctx, ownerUserID, installations, false)
	}
	if err != nil {
		return nil, err
	}
	board = board.forProject(installations, project)
	selected, reason := board.pick(rank)
	s.recordArbitration(ctx, ownerUserID, rank, selected, reason, project.ClientZDR, kind)
	return selected, nil
}

func (s *Service) HasCreditBlockedModel(ctx context.Context, ownerUserID int64, installations []domain.Installation, project domain.ProjectMarks) (bool, error) {
	board, err := s.loadArbitrationBoard(ctx, ownerUserID, installations, false)
	if err != nil {
		return false, err
	}
	board = board.forProject(installations, project)
	return board.arb.HasCreditBlockedModel(board.models, board.accounts), nil
}

// ArbitrateForTool picks the model of a tool that was named without one: among the models of
// that tool the machine offers, at the level asked, by the usual rule (fallback stated). A max model is never taken unless max was asked.
func (s *Service) ArbitrateForTool(ctx context.Context, ownerUserID int64, rank int, toolInsts []domain.Installation, project domain.ProjectMarks, kind string) (*domain.ArbitrationChoice, error) {
	board, err := s.loadArbitrationBoard(ctx, ownerUserID, toolInsts, false)
	if err != nil {
		return nil, err
	}
	usable := domain.WithoutSuspendedInstallations(toolInsts, board.toolAccounts)
	usable = domain.InstallationsForProject(usable, board.toolAccounts, project)
	// The tool was named: whatever keeps its subscription out of the automatic choice no
	// longer counts.
	board.arb = board.arb.ForProject(project, board.toolAccounts).ToolNamed()
	board.models = domain.ModelsOffered(board.models, usable, board.toolAccounts, project, project.ClientZDR)
	if rank < domain.MaxRank {
		kept := board.models[:0:0]
		for _, m := range board.models {
			if domain.MaxGuardRank(m, rank) < domain.MaxRank {
				kept = append(kept, m)
			}
		}
		board.models = kept
	}
	selected, reason := board.pick(rank)
	s.recordArbitration(ctx, ownerUserID, rank, selected, reason, project.ClientZDR, kind)
	return selected, nil
}

// arbitrationSnapshot is what the choice saw, kept with its audit line. An
// unmeasured filling or pace is written null.
type arbitrationSnapshot struct {
	ChosenRank  int      `json:"chosen_rank"`
	Effort      string   `json:"effort"`
	Filling     *float64 `json:"filling"`
	Pace        *float64 `json:"pace"`
	Provider    string   `json:"provider"`
	Rank        int      `json:"rank"`
	ZDRRequired bool     `json:"zdr_required"`
}

func (s *Service) recordArbitration(ctx context.Context, ownerUserID int64, rank int, selected *domain.ArbitrationChoice, reason string, zdrRequired bool, kind string) {
	if selected != nil && ownerUserID > 0 && !isOfferContext(ctx) {
		auditKind := strings.TrimSpace(kind)
		if auditKind == "" {
			auditKind = "spawn"
		}
		snapBytes, _ := json.Marshal(arbitrationSnapshot{
			ChosenRank:  selected.Model.Rank,
			Effort:      selected.Model.Effort,
			Filling:     roundedFilling(selected.Filling),
			Pace:        roundedPace(selected.Pace),
			Provider:    selected.Model.Account,
			Rank:        rank,
			ZDRRequired: zdrRequired,
		})
		_ = s.stores.Levels.RecordArbitrationDecision(ctx, domain.ArbitrationAuditEntry{
			OwnerUserID:     ownerUserID,
			Kind:            auditKind,
			RequestedLevel:  domain.LevelRoles[rank],
			ChosenTool:      selected.Model.Tool,
			ChosenModel:     selected.Model.ID,
			AccountProvider: selected.Model.Account,
			Reason:          reason,
			QuotaSnapshot:   snapBytes,
		})
	}
}

// offersModelForCandidate reports whether models holds cand for its tool and
// subscription, whatever the effort suffix the machine declares it with.
func offersModelForCandidate(models []domain.AvailableModel, cand domain.AvailableModel) bool {
	want := strings.ReplaceAll(domain.BareModelID(cand.ID), ".", "-")
	for _, m := range models {
		if !strings.EqualFold(m.Tool, cand.Tool) {
			continue
		}
		if cand.ToolAccountID > 0 && m.ToolAccountID > 0 && m.ToolAccountID != cand.ToolAccountID {
			continue
		}
		if cand.ToolAccountID > 0 && m.ToolAccountID == 0 && !strings.EqualFold(m.Account, cand.Account) {
			continue
		}
		have := strings.ReplaceAll(domain.BareModelID(m.ID), ".", "-")
		if have == want || strings.HasPrefix(have, want+"-") {
			return true
		}
	}
	return false
}

func ToolDeclaresModels(insts []domain.Installation) bool {
	for _, inst := range insts {
		if len(domain.ExtractDeclaredModelIDs(inst.Capabilities)) > 0 {
			return true
		}
		for _, link := range inst.Accounts {
			if len(domain.ExtractDeclaredModelIDsFromArray(link.Models)) > 0 {
				return true
			}
		}
	}
	return false
}

func FindInstallationByIDOrTool(installations []domain.Installation, targetInstID *int64, tool string) *domain.Installation {
	if targetInstID != nil {
		for i := range installations {
			if installations[i].ID == *targetInstID {
				return &installations[i]
			}
		}
	}
	if tool != "" {
		norm := domain.NormalizeToolAlias(tool)
		for i := range installations {
			if strings.EqualFold(installations[i].Tool, tool) ||
				(norm != "" && strings.EqualFold(domain.NormalizeToolAlias(installations[i].Tool), norm)) {
				return &installations[i]
			}
		}
	}
	return nil
}

// BuildQuotaAccount gathers the quota windows of a provider by scope, leaving out those
// reset since they were read.
func BuildQuotaAccount(provider string, windows []domain.QuotaWindow, now time.Time) domain.QuotaAccount {
	byAcc := make(map[int64][]domain.QuotaWindow)
	var accOrder []int64
	for _, w := range windows {
		if w.ToolAccountID <= 0 {
			continue
		}
		if _, seen := byAcc[w.ToolAccountID]; !seen {
			accOrder = append(accOrder, w.ToolAccountID)
		}
		byAcc[w.ToolAccountID] = append(byAcc[w.ToolAccountID], w)
	}
	if len(accOrder) > 1 {
		var best domain.QuotaAccount
		bestFill := 0.0
		bestKnown := false
		for i, id := range accOrder {
			qa := domain.BuildScopedQuotaAccount(provider, byAcc[id], now)
			fill, known := qa.FillingFor(nil)
			if i == 0 || (known && (!bestKnown || fill < bestFill)) {
				best, bestFill, bestKnown = qa, fill, known
			}
		}
		return best
	}
	return domain.BuildScopedQuotaAccount(provider, windows, now)
}

func shownFilling(filling float64, known bool) *float64 {
	if !known {
		return nil
	}
	return roundedFilling(&filling)
}

func roundedFilling(filling *float64) *float64 {
	if filling == nil {
		return nil
	}
	rounded := round1(*filling)
	return &rounded
}

func shownPace(pace float64, known bool) *float64 {
	if !known {
		return nil
	}
	return roundedPace(&pace)
}

func roundedPace(pace *float64) *float64 {
	if pace == nil {
		return nil
	}
	rounded := domain.Round2(*pace)
	return &rounded
}

func isValidCompatStatus(s string) bool {
	switch s {
	case domain.CompatStatusSupported, domain.CompatStatusUntestedNewer, domain.CompatStatusUnsupportedOlder, domain.CompatStatusUnknown:
		return true
	default:
		return false
	}
}
