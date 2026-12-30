package projects

import (
	"context"
	"errors"
	"fmt"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"strings"
	"time"
)

// CheckSheet runs the anti-leak pre-flight check without persisting.
func (s *Service) CheckSheet(ctx context.Context, actor domain.Actor, repoID int64, in SheetWriteInput) ([]domain.PreflightIssue, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return nil, err
	}
	sheet := domain.ShowableSheet{
		Title:            strings.TrimSpace(in.Title),
		Mission:          strings.TrimSpace(in.Mission),
		Purpose:          in.Purpose,
		WhatToAsk:        in.WhatToAsk,
		Responsibilities: in.Responsibilities,
		OutOfScope:       in.OutOfScope,
		Status:           domain.ProjectStatus(in.Status),
	}
	if ref := domain.ValidateSheetFields(sheet, in.References, in.ProjectKey, in.Reason, false); ref != nil {
		return nil, ref
	}
	if ref := checkLastingKnowledge(in.LastingKnowledge); ref != nil {
		return nil, ref
	}
	opts, err := s.preflightOptions(ctx, repo.OwnerUserID, repo)
	if err != nil {
		return nil, err
	}
	issues := domain.CheckSheetPreflight(sheet, opts)
	if issues == nil {
		issues = []domain.PreflightIssue{}
	}
	return issues, nil
}

// buildShowableSheet normalizes the sheet fields of a write request, with the
// repository status as the default status.
func buildShowableSheet(repo domain.Repository, in SheetWriteInput) (domain.ShowableSheet, string) {
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = repo.Status
	}
	return domain.ShowableSheet{
		Title:            strings.TrimSpace(in.Title),
		Mission:          strings.TrimSpace(in.Mission),
		Purpose:          in.Purpose,
		WhatToAsk:        in.WhatToAsk,
		Responsibilities: in.Responsibilities,
		OutOfScope:       in.OutOfScope,
		Status:           domain.ProjectStatus(status),
	}, status
}

func checkLastingKnowledge(incoming *string) *domain.Refusal {
	return domain.ValidateLastingKnowledge(domain.ResolveLastingKnowledge(incoming, ""))
}

// remoteKeyChange resolves the canonical-key change a sheet write requests
// through its remote field, with the display-name candidates it implies.
func (s *Service) remoteKeyChange(ctx context.Context, repo domain.Repository, in SheetWriteInput) (newKey string, candidates []string, err error) {
	rawRemote := strings.TrimSpace(in.Remote)
	if rawRemote == "" {
		return "", nil, nil
	}
	forgeMap, err := s.ForgeAliasMap(ctx, repo.OwnerUserID)
	if err != nil {
		return "", nil, err
	}
	normKey := domain.NormalizeRemote(rawRemote, forgeMap)
	if normKey == "" {
		return "", nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"remote must be a valid git remote URL.",
			"Provide a valid git remote URL (e.g. git@host:owner/repo.git or https://host/owner/repo).",
			apiv3.FieldProblem{Name: "remote", Problem: "must be a valid git remote URL"},
		)
	}
	normKey = domain.TruncateRunes(normKey, domain.ProjectCanonicalKeyMax)
	if strings.EqualFold(normKey, repo.CanonicalKey) {
		return "", nil, nil
	}
	return normKey, domain.NextDisplayNameCandidatesForRemoteChange(repo.DisplayName, repo.CanonicalKey, normKey), nil
}

func sheetAuthor(actor domain.Actor) (kind string, agentID, sessionID *int64) {
	kind = "agent"
	if actor.Kind == domain.ActorOperator {
		kind = "human"
	}
	if actor.AgentID > 0 {
		id := actor.AgentID
		agentID = &id
	}
	if actor.SessionID > 0 {
		id := actor.SessionID
		sessionID = &id
	}
	return kind, agentID, sessionID
}

// writeSheetInTx applies the canonical-key change, the rename, the new sheet
// version and the alert/drift resolution inside one transaction.
func (s *Service) writeSheetInTx(ctx context.Context, actor domain.Actor, repo domain.Repository, sheet domain.ShowableSheet, status, newName, newCanonicalKey string, nextDisplayCandidates []string, in SheetWriteInput, authorKind string, authorAgentID, authorSessionID *int64, now time.Time) error {
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.promoteSheetKey(txCtx, repo, newCanonicalKey, nextDisplayCandidates, now); err != nil {
			return err
		}
		if err := s.renameSheetRepo(txCtx, repo, newName, now); err != nil {
			return err
		}
		return s.writeSheetVersion(txCtx, actor, repo, sheet, status, in, authorKind, authorAgentID, authorSessionID, now)
	})
}

// promoteSheetKey applies the canonical-key change of a sheet write, with the
// display-name candidates a remote change implies.
func (s *Service) promoteSheetKey(ctx context.Context, repo domain.Repository, newCanonicalKey string, nextDisplayCandidates []string, now time.Time) error {
	if newCanonicalKey == "" {
		return nil
	}
	if err := s.stores.RepositoryKeys.PromoteRepositoryCanonicalKey(ctx, repo.OwnerUserID, repo.ID, newCanonicalKey, repo.CanonicalKey, now); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Conflict(
				apiv3.CodeRepositoryExists,
				fmt.Sprintf("A project with key `%s` already exists.", newCanonicalKey),
				"Use the existing project or merge duplicates via POST /api/v3/projects/same.",
			)
		}
		return err
	}
	if len(nextDisplayCandidates) > 0 {
		if _, _, err := s.stores.RepositoryKeys.UpdateRepositoryDisplayNameIfAvailable(ctx, repo.OwnerUserID, repo.ID, nextDisplayCandidates, now); err != nil {
			return err
		}
	}
	return nil
}

// renameSheetRepo applies the explicit display-name change of a sheet write,
// refusing a name another project already carries.
func (s *Service) renameSheetRepo(ctx context.Context, repo domain.Repository, newName string, now time.Time) error {
	if newName == "" || newName == repo.DisplayName {
		return nil
	}
	_, renamed, err := s.stores.RepositoryKeys.UpdateRepositoryDisplayNameIfAvailable(ctx, repo.OwnerUserID, repo.ID, []string{newName}, now)
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		return err
	}
	if !renamed {
		return domain.Conflict(
			apiv3.CodeDisplayNameTaken,
			fmt.Sprintf("A project named `%s` already exists.", newName),
			"Choose a different display_name.",
		)
	}
	return nil
}

// currentSheetForWrite reads the current sheet version a write decides from; nil
// when the repository has none.
func (s *Service) currentSheetForWrite(ctx context.Context, repo domain.Repository) (*domain.RepositorySheetVersion, error) {
	if repo.CurrentVersion <= 0 {
		return nil, nil
	}
	v, err := s.stores.Sheets.GetSheetVersion(ctx, repo.ID, repo.CurrentVersion)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	return &v, nil
}

// writeSheetVersion creates the next sheet version and settles what it
// supersedes (open alerts and drifts), raising an edit alert when needed.
func (s *Service) writeSheetVersion(ctx context.Context, actor domain.Actor, repo domain.Repository, sheet domain.ShowableSheet, status string, in SheetWriteInput, authorKind string, authorAgentID, authorSessionID *int64, now time.Time) error {
	prev, err := s.currentSheetForWrite(ctx, repo)
	if err != nil {
		return err
	}
	nextVersion := repo.CurrentVersion + 1
	currentKnowledge := ""
	if prev != nil {
		currentKnowledge = prev.LastingKnowledge
	}
	created, err := s.stores.Sheets.CreateSheetVersion(ctx, domain.RepositorySheetVersion{
		RepositoryID:     repo.ID,
		Version:          nextVersion,
		Title:            sheet.Title,
		Mission:          sheet.Mission,
		Purpose:          sheet.Purpose,
		WhatToAsk:        sheet.WhatToAsk,
		Responsibilities: sheet.Responsibilities,
		OutOfScope:       sheet.OutOfScope,
		Status:           status,
		References:       in.References,
		ProjectKey:       in.ProjectKey,
		LastingKnowledge: domain.ResolveLastingKnowledge(in.LastingKnowledge, currentKnowledge),
		AuthorKind:       authorKind,
		AuthorLabel:      domain.ActorAuthorLabel(actor),
		AuthorAgentID:    authorAgentID,
		AuthorSessionID:  authorSessionID,
		AuthorMachine:    actor.MachineName,
		Reason:           strings.TrimSpace(in.Reason),
		PreflightOK:      true,
		PreflightIssues:  []domain.PreflightIssue{},
		CreatedAt:        now,
	})
	if err != nil {
		return err
	}
	if err := s.stores.ProjectMarks.UpdateRepositorySheetMeta(ctx, repo.ID, nextVersion, status, true, now); err != nil {
		return err
	}
	var supersede []string // nil resolves every open alert (a human edit settles them all)
	if authorKind != "human" {
		supersede = []string{"dispute_unanswered"}
	}
	if _, err := s.stores.AlertResolution.ResolveOpenAlertsForRepo(ctx, repo.ID, domain.ActorAuthorLabel(actor), "superseded", supersede, now); err != nil {
		return err
	}
	if _, err := s.stores.Drifts.ResolveOpenDriftsForRepo(ctx, repo.ID, domain.ActorAuthorLabel(actor), "sheet_updated", now); err != nil {
		return err
	}
	if alert := domain.DetectEditAlert(prev, created, now); alert != nil {
		alert.OwnerUserID = repo.OwnerUserID
		if _, err := s.stores.Alerts.CreateAlert(ctx, *alert); err != nil {
			return err
		}
	}
	return nil
}

// WriteSheet validates and persists a new version of a project sheet after the
// anti-leak pre-flight, applying the requested remote-key or display-name change.
func (s *Service) WriteSheet(ctx context.Context, actor domain.Actor, repoID int64, in SheetWriteInput) (ProjectView, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	presences, err := s.stores.Presence.ListPresencesForRepo(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	matches, err := s.sessionMatchesRepo(ctx, actor, repo, presences)
	if err != nil {
		return ProjectView{}, err
	}
	if !matches {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeNotRepositorySession,
			fmt.Sprintf("This session is not declared on project `%s` and cannot modify its sheet.", repo.DisplayName),
			"Only a session working in this project (or the owner via the interface) can update its sheet.",
		)
	}

	sheet, status := buildShowableSheet(repo, in)
	if ref := domain.ValidateSheetFields(sheet, in.References, in.ProjectKey, in.Reason, false); ref != nil {
		return ProjectView{}, ref
	}
	if ref := checkLastingKnowledge(in.LastingKnowledge); ref != nil {
		return ProjectView{}, ref
	}
	newCanonicalKey, nextDisplayCandidates, err := s.remoteKeyChange(ctx, repo, in)
	if err != nil {
		return ProjectView{}, err
	}
	newName := strings.TrimSpace(in.DisplayName)
	if newName != "" {
		nextDisplayCandidates = nil // a chosen name wins over one derived from the remote
		if ref := domain.CheckNewDisplayName(newName); ref != nil {
			return ProjectView{}, ref
		}
	}
	opts, err := s.preflightOptions(ctx, repo.OwnerUserID, repo)
	if err != nil {
		return ProjectView{}, err
	}
	if issues := domain.CheckSheetPreflight(sheet, opts); len(issues) > 0 {
		return ProjectView{}, domain.PreflightRefusal(issues)
	}

	if in.BaseVersion != nil && *in.BaseVersion != repo.CurrentVersion {
		return ProjectView{}, domain.Conflict(
			apiv3.CodeStaleVersion,
			fmt.Sprintf("Sheet version conflict: expected %d, current is %d.", *in.BaseVersion, repo.CurrentVersion),
			"Reload the project sheet and retry with the latest base_version.",
		)
	}

	now := s.clock.Now().UTC()
	authorKind, authorAgentID, authorSessionID := sheetAuthor(actor)
	if err := s.writeSheetInTx(ctx, actor, repo, sheet, status, newName, newCanonicalKey, nextDisplayCandidates, in, authorKind, authorAgentID, authorSessionID, now); err != nil {
		return ProjectView{}, err
	}
	updated, err := s.stores.Repositories.GetRepository(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, updated, true)
}

func (s *Service) VerifySheet(ctx context.Context, actor domain.Actor, repoID int64) (ProjectView, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	presences, err := s.stores.Presence.ListPresencesForRepo(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	matches, err := s.sessionMatchesRepo(ctx, actor, repo, presences)
	if err != nil {
		return ProjectView{}, err
	}
	if !matches {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeNotRepositorySession,
			fmt.Sprintf("This session is not declared on project `%s` and cannot verify its sheet.", repo.DisplayName),
			"Verify the sheet from a session working in this project or from the web interface.",
		)
	}
	if repo.CurrentVersion <= 0 {
		return ProjectView{}, domain.Conflict(
			apiv3.CodeNoVersion,
			fmt.Sprintf("Project `%s` has no sheet to verify yet.", repo.DisplayName),
			"Write a first sheet version before verifying it.",
		)
	}
	now := s.clock.Now().UTC()
	label := domain.ActorAuthorLabel(actor)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.ProjectMarks.VerifyRepository(txCtx, repo.ID, label, now); err != nil {
			return err
		}
		_, err := s.stores.Drifts.ResolveOpenDriftsForRepo(txCtx, repo.ID, label, "verified", now)
		return err
	})
	if err != nil {
		return ProjectView{}, err
	}
	updated, err := s.stores.Repositories.GetRepository(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, updated, true)
}

func (s *Service) DisputeSheet(ctx context.Context, actor domain.Actor, repoID int64, reason string) (ProjectView, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" || len(cleanReason) > domain.ProjectReasonMax {
		return ProjectView{}, domain.InvalidInput(
			apiv3.CodeReasonRequired,
			fmt.Sprintf("Dispute reason must be 1 to %d characters.", domain.ProjectReasonMax),
			"Provide a concise reason for disputing the sheet.",
			apiv3.FieldProblem{Name: "reason", Problem: fmt.Sprintf("1 to %d characters", domain.ProjectReasonMax)},
		)
	}
	now := s.clock.Now().UTC()
	if err := s.stores.ProjectMarks.MarkRepository(ctx, repo.ID, "disputed", cleanReason, domain.ActorAuthorLabel(actor), now); err != nil {
		return ProjectView{}, err
	}
	updated, err := s.stores.Repositories.GetRepository(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, updated, true)
}

func (s *Service) ListVersions(ctx context.Context, actor domain.Actor, repoID int64) ([]domain.RepositorySheetVersion, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return nil, err
	}
	return s.stores.Sheets.ListSheetVersions(ctx, repo.ID)
}

func (s *Service) GetVersion(ctx context.Context, actor domain.Actor, repoID int64, version int) (domain.RepositorySheetVersion, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return domain.RepositorySheetVersion{}, err
	}
	v, err := s.stores.Sheets.GetSheetVersion(ctx, repo.ID, version)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.RepositorySheetVersion{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Version %d not found for project %d.", version, repo.ID),
				"List available versions with GET /api/v3/projects/{repo_id}/versions.",
			)
		}
		return domain.RepositorySheetVersion{}, err
	}
	return v, nil
}

// RestoreVersion restores an older sheet version as a new version (operator only).
func (s *Service) RestoreVersion(ctx context.Context, actor domain.Actor, repoID int64, version int, reason string) (ProjectView, error) {
	return s.restoreVersion(ctx, actor, repoID, version, reason, true)
}

func (s *Service) restoreVersion(ctx context.Context, actor domain.Actor, repoID int64, version int, reason string, resolveAlerts bool) (ProjectView, error) {
	if ref := domain.CheckHumanOperatorOnly(actor, apiv3.CodeNotOperator, "Only the human operator can restore a previous sheet version.", "Use the web interface to restore a sheet version."); ref != nil {
		return ProjectView{}, ref
	}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	oldVer, err := s.stores.Sheets.GetSheetVersion(ctx, repo.ID, version)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ProjectView{}, domain.NotFound(apiv3.CodeNotFound, "Sheet version not found.", "Check the version number.")
		}
		return ProjectView{}, err
	}
	opts, err := s.preflightOptions(ctx, repo.OwnerUserID, repo)
	if err != nil {
		return ProjectView{}, err
	}
	issues := domain.CheckSheetPreflight(domain.ProjectShowableSheet(&oldVer), opts)
	if issues == nil {
		issues = []domain.PreflightIssue{}
	}
	preflightOK := len(issues) == 0 && strings.TrimSpace(oldVer.Title) != ""
	now := s.clock.Now().UTC()
	label := domain.ActorAuthorLabel(actor)
	note := strings.TrimSpace(reason)
	if note == "" {
		note = fmt.Sprintf("Restored from v%d", version)
	}
	restoredFrom := oldVer.Version
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		nextVer := repo.CurrentVersion + 1
		if _, err := s.stores.Sheets.CreateSheetVersion(txCtx, domain.RepositorySheetVersion{
			RepositoryID:     repo.ID,
			Version:          nextVer,
			Title:            oldVer.Title,
			Mission:          oldVer.Mission,
			Purpose:          oldVer.Purpose,
			WhatToAsk:        oldVer.WhatToAsk,
			Responsibilities: oldVer.Responsibilities,
			OutOfScope:       oldVer.OutOfScope,
			Status:           repo.Status,
			References:       oldVer.References,
			ProjectKey:       oldVer.ProjectKey,
			LastingKnowledge: oldVer.LastingKnowledge,
			AuthorKind:       "human",
			AuthorLabel:      label,
			Reason:           note,
			PreflightOK:      preflightOK,
			PreflightIssues:  issues,
			RestoredFrom:     &restoredFrom,
			CreatedAt:        now,
		}); err != nil {
			return err
		}
		if err := s.stores.ProjectMarks.UpdateRepositorySheetMeta(txCtx, repo.ID, nextVer, repo.Status, true, now); err != nil {
			return err
		}
		if !preflightOK {
			markReason := fmt.Sprintf("Restored from v%d with %d pre-flight issue(s) or empty title", version, len(issues))
			if err := s.stores.ProjectMarks.MarkRepository(txCtx, repo.ID, "to_review", markReason, label, now); err != nil {
				return err
			}
		}
		if resolveAlerts {
			if _, err := s.stores.AlertResolution.ResolveOpenAlertsForRepo(txCtx, repo.ID, label, "superseded", nil, now); err != nil {
				return err
			}
		}
		_, err := s.stores.Drifts.ResolveOpenDriftsForRepo(txCtx, repo.ID, label, "sheet_updated", now)
		return err
	})
	if err != nil {
		return ProjectView{}, err
	}
	updated, err := s.stores.Repositories.GetRepository(ctx, repo.ID)
	if err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, updated, true)
}
