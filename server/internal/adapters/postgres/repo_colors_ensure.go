package postgres

// Registration of a repository (project) color at its first appearance:
// a write path, never a read.

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

// ensureRepositoryColor registers the Network color slot of a repository the
// first time it appears for its owner: the least-used slot of the palette, so
// the color never depends on the display that happens to show it first. A slot
// the operator chose is never overwritten (ON CONFLICT DO NOTHING).
func ensureRepositoryColor(ctx context.Context, q Querier, ownerUserID, repositoryID int64, now time.Time) error {
	if ownerUserID <= 0 || repositoryID <= 0 {
		return nil
	}
	var displayName, canonicalKey string
	err := q.QueryRow(ctx, `
		SELECT COALESCE(display_name, ''), COALESCE(canonical_key, '')
		FROM repositories
		WHERE id = $1
	`, repositoryID).Scan(&displayName, &canonicalKey)
	if err != nil {
		return fmt.Errorf("load repository %d for color registration: %w", repositoryID, err)
	}
	islandKey := domain.ProjectIslandKey(domain.ProjectIndexRepo{
		DisplayName:  displayName,
		CanonicalKey: canonicalKey,
	})
	if islandKey == "" {
		return nil
	}
	usedSlots, err := listOwnerRepoColorSlots(ctx, q, ownerUserID)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at)
		VALUES ($1, $2, $3, NULL, 'system', $4)
		ON CONFLICT (owner_user_id, repo) DO NOTHING
	`, ownerUserID, islandKey, domain.LeastUsedRepoColorSlot(usedSlots), now); err != nil {
		return fmt.Errorf("register color for repository %d: %w", repositoryID, err)
	}
	return nil
}

// listOwnerRepoColorSlots returns the slots already assigned to a user's
// active projects: colors of merged-away projects do not occupy the palette,
// so two projects visible at the same time never share a tint through them.
func listOwnerRepoColorSlots(ctx context.Context, q Querier, ownerUserID int64) ([]int, error) {
	repoRows, err := q.Query(ctx, `
		SELECT COALESCE(display_name, ''), COALESCE(canonical_key, '')
		FROM repositories
		WHERE owner_user_id = $1 AND merged_into_id IS NULL
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list active repositories of owner %d: %w", ownerUserID, err)
	}
	defer repoRows.Close()
	activeKeys := make(map[string]struct{})
	for repoRows.Next() {
		var displayName, canonicalKey string
		if err := repoRows.Scan(&displayName, &canonicalKey); err != nil {
			return nil, fmt.Errorf("scan active repository: %w", err)
		}
		if key := domain.ProjectIslandKey(domain.ProjectIndexRepo{
			DisplayName:  displayName,
			CanonicalKey: canonicalKey,
		}); key != "" {
			activeKeys[key] = struct{}{}
		}
	}
	if err := repoRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active repositories of owner %d: %w", ownerUserID, err)
	}

	colorRows, err := q.Query(ctx, `SELECT repo, slot FROM repo_colors WHERE owner_user_id = $1`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list repo color slots of owner %d: %w", ownerUserID, err)
	}
	defer colorRows.Close()
	var slots []int
	for colorRows.Next() {
		var repo string
		var s int
		if err := colorRows.Scan(&repo, &s); err != nil {
			return nil, fmt.Errorf("scan repo color slot: %w", err)
		}
		if _, active := activeKeys[repo]; active {
			slots = append(slots, s)
		}
	}
	return slots, colorRows.Err()
}
