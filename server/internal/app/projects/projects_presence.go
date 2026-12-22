package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// -- Presences & collector drifts --------------------------------------------

// WritePresence writes declared presence for a repository on a machine.
func (s *Service) WritePresence(ctx context.Context, actor domain.Actor, repoID int64, machineName, path, role string, confirmed bool) (ProjectView, error) {
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	if actor.Kind != domain.ActorOperator && !strings.EqualFold(actor.MachineName, machineName) {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("A session on `%s` cannot write declared presence for `%s`.", actor.MachineName, machineName),
			fmt.Sprintf("Declare presence from a session running on `%s`.", machineName),
		)
	}
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" || len(cleanPath) > domain.ProjectPathMax {
		return ProjectView{}, domain.InvalidInput(apiv3.CodeInvalidField, "path is required.", "Provide a valid filesystem path.")
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, repo.OwnerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ProjectView{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", machineName), "Verify the machine name.")
		}
		return ProjectView{}, err
	}
	if ref, err := s.guardPresenceChange(ctx, actor, repo, m, cleanPath, confirmed); err != nil {
		return ProjectView{}, err
	} else if ref != nil {
		return ProjectView{}, ref
	}
	if _, err := s.stores.Presence.UpsertPresence(ctx, domain.RepositoryPresence{
		RepositoryID: repo.ID,
		MachineID:    m.ID,
		Path:         cleanPath,
		Role:         strings.TrimSpace(role),
		UpdatedAt:    s.clock.Now().UTC(),
		UpdatedBy:    domain.ActorAuthorLabel(actor),
	}); err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, repo, false)
}

// guardPresenceChange refuses, with 409, an explicit declaration that needs a
// confirmation. Only the interface operator is exempt: a person in the interface
// chooses the folder knowingly. A session, even one the person launched, and the CLI
// are never exempt.
func (s *Service) guardPresenceChange(ctx context.Context, actor domain.Actor, repo domain.Repository, m domain.Machine, newPath string, confirmed bool) (*domain.Refusal, error) {
	if actor.Kind == domain.ActorOperator {
		return nil, nil
	}
	return s.checkPresenceChange(ctx, repo, m, newPath, confirmed)
}

// checkPresenceChange gathers what domain.CheckPresenceChange decides from: the folder
// the repository declares on the machine, the live sessions still working in it, and
// the project that already declares the requested folder.
func (s *Service) checkPresenceChange(ctx context.Context, repo domain.Repository, m domain.Machine, newPath string, confirmed bool) (*domain.Refusal, error) {
	if confirmed {
		return nil, nil
	}
	presences, err := s.stores.Presence.ListPresencesForRepo(ctx, repo.ID)
	if err != nil {
		return nil, err
	}
	var declared string
	for _, p := range presences {
		if p.MachineID == m.ID && p.ArchivedAt == nil {
			declared = p.Path
		}
	}
	in := domain.PresenceChange{ProjectName: repo.DisplayName, MachineName: m.Name, DeclaredPath: declared, NewPath: newPath}
	if declared != "" {
		since := s.clock.Now().UTC().Add(-domain.RepositoryMoveLiveWindow)
		if in.OtherLiveFolders, err = s.stores.Presence.ListLiveSessionFolders(ctx, repo.ID, m.ID, since); err != nil {
			return nil, err
		}
	}
	owner, found, err := s.stores.RepositoryLookups.GetRepositoryByPresencePath(ctx, repo.OwnerUserID, m.ID, newPath)
	if err != nil {
		return nil, err
	}
	if found && owner.ID != repo.ID {
		in.ClaimedBy = owner.DisplayName
	}
	return domain.CheckPresenceChange(in), nil
}

// WriteMeasuredPresence stores collector-measured host metadata for a repository presence.
func (s *Service) WriteMeasuredPresence(ctx context.Context, actor domain.Actor, repoID int64, machineName string, in MeasuredPresenceInput) (ProjectView, error) {
	if ref := domain.CheckCollectorOnly(actor); ref != nil {
		return ProjectView{}, ref
	}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return ProjectView{}, err
	}
	if !strings.EqualFold(actor.MachineName, machineName) {
		return ProjectView{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("Machine `%s` cannot write measured presence for `%s`.", actor.MachineName, machineName),
			fmt.Sprintf("Push measured presence using the token of `%s`.", machineName),
		)
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, repo.OwnerUserID, machineName)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ProjectView{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", machineName), "Verify the machine name.")
		}
		return ProjectView{}, err
	}
	norm, ref := domain.NormalizeMeasuredPresence(domain.MeasuredPresence{
		SystemdUnits:  in.SystemdUnits,
		Timers:        in.Timers,
		K3sNamespaces: in.K3sNamespaces,
		Ports:         in.Ports,
		Domains:       in.Domains,
	})
	if ref != nil {
		return ProjectView{}, ref
	}
	now := s.clock.Now().UTC()
	measuredAt := now
	if raw := strings.TrimSpace(in.MeasuredAt); raw != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			measuredAt = parsed.UTC()
		} else if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			measuredAt = parsed.UTC()
		}
	}
	if _, err := s.stores.Presence.UpsertMeasuredPresence(ctx, repo.ID, m.ID, in.Path, norm, measuredAt, actor.MachineName, now); err != nil {
		return ProjectView{}, err
	}
	return s.hydrateSingle(ctx, repo, false)
}

// pushDriftOne resolves and records one drift of a batch; found is false when
// the drift names no known project of the owner (then it is ignored).
func (s *Service) pushDriftOne(ctx context.Context, actor domain.Actor, m domain.Machine, forgeMap map[string]string, idx int, item domain.DriftInput, now time.Time, res *PushDriftsResult) error {
	hasTarget := (item.RepositoryID != nil && *item.RepositoryID > 0) ||
		strings.TrimSpace(item.DisplayName) != "" || strings.TrimSpace(item.CanonicalKey) != "" || strings.TrimSpace(item.Path) != ""
	if !hasTarget {
		return domain.InvalidInput(apiv3.CodeInvalidField,
			fmt.Sprintf("drifts[%d] must identify a project via repository_id, display_name, canonical_key, or path.", idx),
			"Provide at least one project identifier on each drift entry.")
	}
	norm, ref := domain.NormalizeDriftItem(item, now)
	if ref != nil {
		return ref
	}
	repo, found, err := s.resolveCollectorTarget(ctx, actor.UserID, m.ID, forgeMap, item)
	if err != nil {
		return err
	}
	if !found {
		res.Ignored++
		res.Items = append(res.Items, PushDriftItem{Status: "ignored", Fingerprint: norm.Fingerprint})
		return nil
	}
	norm.OwnerUserID = actor.UserID
	norm.RepositoryID = repo.ID
	norm.MachineID = m.ID
	norm.CreatedAt = now
	saved, isNew, err := s.stores.Drifts.InsertDriftIfNew(ctx, norm)
	if err != nil {
		return err
	}
	status := "deduplicated"
	if isNew {
		res.Created++
		status = "created"
	} else {
		res.Deduplicated++
	}
	res.Items = append(res.Items, PushDriftItem{Status: status, Fingerprint: saved.Fingerprint, Drift: &saved, DisplayName: repo.DisplayName})
	return nil
}

// PushDrifts records a batch of repository drifts reported by a collector machine.
func (s *Service) PushDrifts(ctx context.Context, actor domain.Actor, in PushDriftsInput) (PushDriftsResult, error) {
	if ref := domain.CheckCollectorOnly(actor); ref != nil {
		return PushDriftsResult{}, ref
	}
	if len(in.Drifts) > domain.DriftBatchMax {
		return PushDriftsResult{}, domain.InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("At most %d drifts per batch.", domain.DriftBatchMax), "Split the batch.")
	}
	targetMachine := strings.TrimSpace(in.Machine)
	if targetMachine == "" {
		targetMachine = actor.MachineName
	}
	if !strings.EqualFold(actor.MachineName, targetMachine) {
		return PushDriftsResult{}, domain.Forbidden(
			apiv3.CodeOtherMachine,
			fmt.Sprintf("Machine `%s` cannot push drifts for `%s`.", actor.MachineName, targetMachine),
			"Push drifts from the machine itself.",
		)
	}
	m, err := s.stores.PresenceActivity.FindMachineByName(ctx, actor.UserID, targetMachine)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return PushDriftsResult{}, domain.NotFound(apiv3.CodeNoMachine, fmt.Sprintf("Unknown machine `%s`.", targetMachine), "Verify the machine name.")
		}
		return PushDriftsResult{}, err
	}

	now := s.clock.Now().UTC()
	forgeMap, err := s.ForgeAliasMap(ctx, actor.UserID)
	if err != nil {
		return PushDriftsResult{}, err
	}
	res := PushDriftsResult{Machine: m.Name, Items: make([]PushDriftItem, 0, len(in.Drifts))}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		for idx, item := range in.Drifts {
			if err := s.pushDriftOne(txCtx, actor, m, forgeMap, idx, item, now, &res); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return PushDriftsResult{}, err
	}
	return res, nil
}

// PushDriftsResult summarizes a pushed drift batch.
type PushDriftsResult struct {
	Machine      string
	Created      int
	Deduplicated int
	Ignored      int
	Items        []PushDriftItem
}

// PushDriftItem is the outcome of one pushed drift.
type PushDriftItem struct {
	Status      string
	Fingerprint string
	DisplayName string
	Drift       *domain.RepositoryDrift
}

// resolveCollectorTarget finds the active repository a collector drift refers to.
// An unknown target is reported as not found (never an error) so one unknown repository
// does not abort the batch.
func (s *Service) resolveCollectorTarget(ctx context.Context, ownerID, machineID int64, forgeMap map[string]string, item domain.DriftInput) (domain.Repository, bool, error) {
	active := func(r domain.Repository) (domain.Repository, bool, error) {
		r, err := s.resolveActiveRepository(ctx, r)
		return r, err == nil, err
	}
	if item.RepositoryID != nil && *item.RepositoryID > 0 {
		repo, err := s.stores.Repositories.GetRepository(ctx, *item.RepositoryID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.Repository{}, false, nil
			}
			return domain.Repository{}, false, err
		}
		if repo.OwnerUserID != ownerID {
			return domain.Repository{}, false, nil
		}
		return active(repo)
	}
	if name := strings.TrimSpace(item.DisplayName); name != "" {
		if repo, ok, err := s.stores.Repositories.GetRepositoryByName(ctx, ownerID, name); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return repo, true, nil
		}
	}
	if raw := strings.TrimSpace(item.CanonicalKey); raw != "" {
		key := domain.NormalizeRemote(raw, forgeMap)
		if key == "" {
			key = raw
		}
		if repo, ok, err := s.stores.Repositories.GetRepositoryByCanonicalKey(ctx, ownerID, key); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return active(repo)
		}
	}
	if path := strings.TrimSpace(item.Path); path != "" {
		if repo, ok, err := s.stores.RepositoryLookups.GetRepositoryByPresencePath(ctx, ownerID, machineID, path); err != nil {
			return domain.Repository{}, false, err
		} else if ok {
			return active(repo)
		}
	}
	return domain.Repository{}, false, nil
}
