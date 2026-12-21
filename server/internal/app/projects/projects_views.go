package projects

import (
	"context"

	"odea/server/internal/domain"
	projectports "odea/server/internal/ports/projects"
)

// ProjectMachineItem carries a machine summary with its computed online status.
type ProjectMachineItem struct {
	ID     int64
	Name   string
	Kind   string
	Online bool
}

// IsSessionLiaison reports whether sessionID is registered as a liaison session on any availability.
func (s *Service) IsSessionLiaison(ctx context.Context, sessionID int64) (bool, error) {
	if sessionID <= 0 {
		return false, nil
	}
	return s.stores.Views.IsSessionLiaison(ctx, sessionID)
}

// ListProjectActiveAgents returns active agents and open session counts for repoDisplayName.
func (s *Service) ListProjectActiveAgents(ctx context.Context, repoDisplayName string, ownerUserID int64) ([]projectports.ActiveAgentRow, error) {
	if repoDisplayName == "" {
		return []projectports.ActiveAgentRow{}, nil
	}
	return s.stores.Views.ListProjectActiveAgents(ctx, repoDisplayName, ownerUserID)
}

// ListRepositoryMandateHistory returns all mandate grants and revocations for repositoryID.
func (s *Service) ListRepositoryMandateHistory(ctx context.Context, repositoryID, ownerUserID int64) ([]projectports.RepositoryMandateHistoryRow, error) {
	if repositoryID <= 0 {
		return []projectports.RepositoryMandateHistoryRow{}, nil
	}
	return s.stores.Views.ListRepositoryMandateHistory(ctx, repositoryID, ownerUserID)
}

// ListRepositoryMergedSources returns active merged source repositories for repositoryID.
func (s *Service) ListRepositoryMergedSources(ctx context.Context, repositoryID, ownerUserID int64) ([]projectports.RepositoryMergedSourceRow, error) {
	if repositoryID <= 0 {
		return []projectports.RepositoryMergedSourceRow{}, nil
	}
	return s.stores.Views.ListRepositoryMergedSources(ctx, repositoryID, ownerUserID)
}

// GetSheetVersionAuthors returns the optional author attribution fields for versionID.
func (s *Service) GetSheetVersionAuthors(ctx context.Context, versionID int64) (projectports.SheetVersionAuthorsRow, error) {
	if versionID <= 0 {
		return projectports.SheetVersionAuthorsRow{}, nil
	}
	return s.stores.Views.GetSheetVersionAuthors(ctx, versionID)
}

// ListForgeAliasesByOwner returns all forge host aliases owned by ownerUserID.
func (s *Service) ListForgeAliasesByOwner(ctx context.Context, ownerUserID int64) ([]domain.ForgeAliasRow, error) {
	if ownerUserID <= 0 {
		return []domain.ForgeAliasRow{}, nil
	}
	return s.stores.ViewLookups.ListForgeAliasesByOwner(ctx, ownerUserID)
}

// ListProjectMachines returns non-retired machines with their liveness evaluated at the current time.
func (s *Service) ListProjectMachines(ctx context.Context, platformAdmin bool, ownerUserID int64) ([]ProjectMachineItem, error) {
	rows, err := s.stores.ViewLookups.ListProjectMachines(ctx, platformAdmin, ownerUserID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	out := make([]ProjectMachineItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, ProjectMachineItem{
			ID:     row.ID,
			Name:   row.Name,
			Kind:   row.Kind,
			Online: domain.IsMachineOnline(row.Live, now, domain.MachineConnectorWindow, domain.MachineSessionWindow),
		})
	}
	return out, nil
}

// ListRepositoryKeysByIDs returns canonical keys indexed by repository ID.
func (s *Service) ListRepositoryKeysByIDs(ctx context.Context, repositoryIDs []int64) (map[int64]string, error) {
	if len(repositoryIDs) == 0 {
		return map[int64]string{}, nil
	}
	return s.stores.ViewLookups.ListRepositoryKeysByIDs(ctx, repositoryIDs)
}

// ListRepositoryAlertDiffs returns raw JSON diff bytes indexed by alert ID.
func (s *Service) ListRepositoryAlertDiffs(ctx context.Context, alertIDs []int64) (map[int64][]byte, error) {
	if len(alertIDs) == 0 {
		return map[int64][]byte{}, nil
	}
	return s.stores.ViewLookups.ListRepositoryAlertDiffs(ctx, alertIDs)
}
