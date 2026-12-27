package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// arbitrationBoard holds all that decides which model serves a level at one
// moment: a launch picks from it, and the levels panel shows it.
type arbitrationBoard struct {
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

// forProject is the board narrowed to what the marks of a project allow on these
// installations.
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

// spentCredit is the window that leaves a model's subscription without credit, nil when
// it has some.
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

// candidates evaluates every model of a level; choice is the one it gives, nil
// when none of them does.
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

func (s *Service) arbitrateForRank(ctx context.Context, ownerUserID int64, rank int, installations []domain.Installation, project domain.ProjectMarks, kind string, exclude []domain.TriedAttempt) (*domain.ArbitrationChoice, error) {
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

// arbitrateForTool picks the model of a tool that was named without one: among the models of
// that tool the machine offers, at the level asked, by the usual rule (fallback stated). A max model is never taken unless max was asked.
func (s *Service) arbitrateForTool(ctx context.Context, ownerUserID int64, rank int, toolInsts []domain.Installation, project domain.ProjectMarks, kind string) (*domain.ArbitrationChoice, error) {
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

// HandoffLevelFallback returns the level fallback of a handoff, nil when its
// successor gets the level asked for.
func HandoffLevelFallback(h domain.Handoff) *domain.LevelFallback {
	return shared.StoredLevelFallback(shared.ReadStoredObject(h.Parameters))
}

func toolDeclaresModels(insts []domain.Installation) bool {
	for _, inst := range insts {
		if len(domain.ExtractDeclaredModelIDs(inst.Capabilities)) > 0 {
			return true
		}
	}
	return false
}

// buildDeclaredModelMap indexes an installation's declared model IDs by
// lowercase full ID, BareModelID and canonical family name -> declared ID.
// The canonical key lets a bare grid name resolve a `:free` declared id
// (e.g. "glm-5.3" for "kilo/z-ai/glm-5.3:free"), as in arbitration_catalog.
func buildDeclaredModelMap(rawCaps []byte) map[string]string {
	ids := domain.ExtractDeclaredModelIDs(rawCaps)
	if len(ids) == 0 {
		return nil
	}
	declared := make(map[string]string, len(ids))
	for _, id := range ids {
		low := strings.ToLower(id)
		if _, exists := declared[low]; !exists {
			declared[low] = id
		}
		if bare := domain.BareModelID(id); bare != "" && bare != low {
			if _, exists := declared[bare]; !exists {
				declared[bare] = id
			}
		}
		if canon := domain.CanonicalModelID(id); canon != "" && canon != low && canon != domain.BareModelID(id) {
			if _, exists := declared[canon]; !exists {
				declared[canon] = id
			}
		}
	}
	return declared
}

func findInstallationByIDOrTool(installations []domain.Installation, targetInstID *int64, tool string) *domain.Installation {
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
			qa := buildSingleQuotaAccount(provider, byAcc[id], now)
			fill, known := qa.FillingFor(nil)
			if i == 0 || (known && (!bestKnown || fill < bestFill)) {
				best, bestFill, bestKnown = qa, fill, known
			}
		}
		return best
	}
	return buildSingleQuotaAccount(provider, windows, now)
}

func buildSingleQuotaAccount(provider string, windows []domain.QuotaWindow, now time.Time) domain.QuotaAccount {
	scopes := make(map[string]domain.QuotaAccount)
	for _, w := range windows {
		name := strings.ToLower(strings.TrimSpace(w.Scope))
		scope, ok := scopes[name]
		if !ok {
			scope = domain.QuotaAccount{
				Provider: provider,
				Quotas:   make(map[string]float64),
				Resets:   make(map[string]*time.Time),
				Now:      now,
			}
			scopes[name] = scope
		}
		if !domain.WindowEnabled(w, now) {
			continue
		}
		scope.Quotas[w.WindowName] = *w.Utilization
		scope.Resets[w.WindowName] = w.ResetsAt
	}
	return domain.QuotaAccount{Provider: provider, Now: now, Scopes: scopes}
}

// shownFilling is a filling as the interface shows it, nil without a reading.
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

// shownPace is a pace as the interface shows it, nil without a reading.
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

// launchCheckSomeToolAvailable refuses a machine with no tool to pick from: the
// consent it waits for is named before the generic refusal.
func (s *Service) launchCheckSomeToolAvailable(ctx context.Context, actorKind domain.ActorKind, rc launchRefusalContext, machineName string, snap launchMachineSnapshot, sel launchSelection) error {
	if len(snap.available) > 0 {
		return nil
	}
	if inst := consentBlockedInstallation("", snap.declared, snap.choices); inst != nil {
		ref := domain.ConsentRequiredRefusal(actorKind, machineName, inst.Tool)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return ref
	}
	if len(snap.declared) == 0 {
		return nil
	}
	ref := domain.InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("No confirmed spawnable tools are available on machine %q.", machineName),
		fmt.Sprintf("Confirm at least one installed tool on %s in the Machines view.", machineName),
		apiv3.FieldProblem{Name: "tool", Problem: "no confirmed tool available on target machine"},
	)
	s.notifyLaunchRefusal(ctx, rc, sel, ref)
	return ref
}

func (s *Service) launchArbitrateUnsetToolModel(ctx context.Context, actorKind domain.ActorKind, in LaunchSessionInput, rc launchRefusalContext, machineName string, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, usableInstallations []domain.Installation, rank int, sel launchSelection, exclude []domain.TriedAttempt) (int, launchSelection, error) {
	if rank == 0 && sel.Tool == "" && sel.Model == "" {
		rank = domain.StandardRank
	}
	if err := s.launchCheckSomeToolAvailable(ctx, actorKind, rc, machineName, snap, sel); err != nil {
		return rank, sel, err
	}
	// An explicit effort wins over the one the arbitrated model asks for.
	sel.effort = strings.TrimSpace(in.Reasoning)
	if sel.effort != "" {
		sel.levelReason = "effort " + sel.effort + " was asked"
	}
	if sel.Tool == "" && len(snap.unsuspended) > 0 && len(usableInstallations) == 0 {
		ref := domain.NoToolForProject(project, machineName)
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return rank, sel, ref
	}
	if sel.Tool == "" && sel.Model == "" && rank > 0 && len(snap.available) > 0 {
		var choice *domain.ArbitrationChoice
		var err error
		if project.ClientZDR {
			choice, err = s.pickForClient(ctx, clientPick{
				OwnerUserID: ownerUserID, Rank: rank, Installations: usableInstallations, Kind: "spawn", Project: project, Exclude: exclude,
			})
		} else {
			choice, err = s.arbitrateForRank(ctx, ownerUserID, rank, usableInstallations, project, "spawn", exclude)
		}
		if ref := asRefusal(err); ref != nil {
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return rank, sel, ref
		}
		if err != nil {
			return rank, sel, err
		}
		if choice != nil {
			sel.Tool = choice.Model.Tool
			sel.Model = choice.Model.ID
			sel.Provider = strings.ToLower(strings.TrimSpace(choice.Model.Account))
			if choice.Model.ToolAccountID > 0 {
				id := choice.Model.ToolAccountID
				sel.AccountID = &id
			}
			if sel.effort == "" {
				sel.effort = choice.Model.Effort
			}
			if choice.Unavailable != "" {
				sel.levelReason = choice.Unavailable
			}
		} else if len(exclude) > 0 {
			// A retry chain (#1007 A): the arbitration found nothing among the
			// subscriptions not yet tried — no candidate left, refuse at once
			// instead of falling through to the first installation.
			ref := domain.NoChainCandidateLeft(in.Role)
			s.notifyLaunchRefusal(ctx, rc, sel, ref)
			return rank, sel, ref
		}
	}
	return rank, sel, nil
}

func (s *Service) launchPickModelForChosenTool(ctx context.Context, rc launchRefusalContext, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, usableInstallations []domain.Installation, rank int, sel launchSelection) (launchSelection, error) {
	if !project.ClientZDR && domain.IsToolOwnPick(sel.Model) {
		// "auto" and "default" leave the pick to the tool: Odea picks instead (a client
		// project refuses them below, as it always did).
		sel.Model = ""
	}
	if sel.Model == "" && domain.NeedsZDRModel(project, sel.Tool, sel.Model, snap.available, snap.ownerAccounts) {
		return s.launchPickZDRModel(ctx, rc, ownerUserID, project, snap, rank, sel)
	}
	if sel.Model == "" {
		if toolInsts := installationsOfTool(usableInstallations, sel.Tool); toolDeclaresModels(toolInsts) {
			return s.launchPickDeclaredToolModel(ctx, ownerUserID, project, toolInsts, rank, sel)
		}
	}
	return sel, nil
}

func (s *Service) launchPickZDRModel(ctx context.Context, rc launchRefusalContext, ownerUserID int64, project domain.ProjectMarks, snap launchMachineSnapshot, rank int, sel launchSelection) (launchSelection, error) {
	pickRank := rank
	if pickRank == 0 {
		pickRank = domain.StandardRank
	}
	choice, err := s.pickForClient(ctx, clientPick{
		OwnerUserID: ownerUserID, Rank: pickRank, Installations: installationsOfTool(snap.available, sel.Tool),
		Kind: "spawn", Project: project, ToolNamed: true,
	})
	if ref := asRefusal(err); ref != nil {
		s.notifyLaunchRefusal(ctx, rc, sel, ref)
		return sel, ref
	}
	if err != nil {
		return sel, err
	}
	sel.Model = choice.Model.ID
	if p := strings.ToLower(strings.TrimSpace(choice.Model.Account)); p != "" {
		sel.Provider = p
	}
	if choice.Model.ToolAccountID > 0 {
		id := choice.Model.ToolAccountID
		sel.AccountID = &id
	}
	if choice.Unavailable != "" {
		sel.levelReason = choice.Unavailable
	}
	return sel, nil
}

func (s *Service) launchPickDeclaredToolModel(ctx context.Context, ownerUserID int64, project domain.ProjectMarks, toolInsts []domain.Installation, rank int, sel launchSelection) (launchSelection, error) {
	// A tool named without a model never runs on its own default, which may be a max
	// model: Odea picks among the models of that tool, at the level asked or standard.
	pickRank := rank
	if pickRank == 0 {
		pickRank = domain.StandardRank
	}
	choice, err := s.arbitrateForTool(ctx, ownerUserID, pickRank, toolInsts, project, "spawn")
	if err != nil {
		return sel, err
	}
	// No model Odea may pick (none, or only a max one nobody asked for): the tool keeps
	// its own choice, and the max-tier guardrail below judges it as before.
	if choice != nil && (domain.MaxGuardRank(choice.Model, pickRank) < domain.MaxRank || pickRank >= domain.MaxRank) {
		sel.Model = choice.Model.ID
		if p := strings.ToLower(strings.TrimSpace(choice.Model.Account)); p != "" {
			sel.Provider = p
		}
		if choice.Model.ToolAccountID > 0 {
			id := choice.Model.ToolAccountID
			sel.AccountID = &id
		}
		if sel.effort == "" {
			sel.effort = choice.Model.Effort
		}
		if choice.Unavailable != "" {
			sel.levelReason = choice.Unavailable
		}
	}
	return sel, nil
}
