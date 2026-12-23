package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/reqcache"
)

// loadProjectIndexesByOwners returns each owner's project index and, for responder agents,
// the repository they answer for (the lowest repository id wins). It is best effort: a part
// that cannot be read stays empty. Callers that must know use loadProjectIndexesByOwnersChecked.
func loadProjectIndexesByOwners(
	ctx context.Context,
	q Querier,
	ownerIDs []int64,
) (map[int64]*domain.ProjectIndex, map[int64]int64) {
	indexes, responders, _ := loadProjectIndexesByOwnersChecked(ctx, q, ownerIDs)
	return indexes, responders
}

// loadProjectIndexesByOwnersChecked is loadProjectIndexesByOwners with the first read error.
// An owner whose read failed keeps a partial index, and that index is not kept in the request
// cache, so a later read of the same request tries again.
func loadProjectIndexesByOwnersChecked(
	ctx context.Context,
	q Querier,
	ownerIDs []int64,
) (map[int64]*domain.ProjectIndex, map[int64]int64, error) {
	cache := reqcache.ProjectIndexesFrom(ctx)
	if cache == nil {
		indexes, respByOwner, err := loadProjectIndexesByOwnersUncached(ctx, q, ownerIDs)
		return indexes, mergeResponderRepos(ownerIDs, respByOwner), err
	}
	var missing []int64
	seenMissing := make(map[int64]struct{}, len(ownerIDs))
	for _, oid := range ownerIDs {
		if _, ok := cache.Get(oid); !ok {
			if _, dup := seenMissing[oid]; !dup {
				seenMissing[oid] = struct{}{}
				missing = append(missing, oid)
			}
		}
	}
	indexes := make(map[int64]*domain.ProjectIndex, len(ownerIDs))
	respByOwner := make(map[int64]map[int64]int64, len(ownerIDs))
	var loadErr error
	if len(missing) > 0 {
		loaded, loadedResp, err := loadProjectIndexesByOwnersUncached(ctx, q, missing)
		loadErr = err
		for _, oid := range missing {
			indexes[oid] = loaded[oid]
			respByOwner[oid] = loadedResp[oid]
			if err == nil {
				cache.Put(oid, reqcache.OwnerIndex{Index: loaded[oid], Responders: loadedResp[oid]})
			}
		}
	}
	for _, oid := range ownerIDs {
		if _, ok := indexes[oid]; ok {
			continue
		}
		c, _ := cache.Get(oid)
		indexes[oid] = c.Index
		respByOwner[oid] = c.Responders
	}
	return indexes, mergeResponderRepos(ownerIDs, respByOwner), loadErr
}

func mergeResponderRepos(ownerIDs []int64, respByOwner map[int64]map[int64]int64) map[int64]int64 {
	out := make(map[int64]int64)
	for _, oid := range ownerIDs {
		for agentID, repoID := range respByOwner[oid] {
			if prev, ok := out[agentID]; !ok || repoID < prev {
				out[agentID] = repoID
			}
		}
	}
	return out
}

func loadProjectIndexesByOwnersUncached(
	ctx context.Context,
	q Querier,
	ownerIDs []int64,
) (map[int64]*domain.ProjectIndex, map[int64]map[int64]int64, error) {
	indexes := make(map[int64]*domain.ProjectIndex, len(ownerIDs))
	if len(ownerIDs) == 0 {
		return indexes, make(map[int64]map[int64]int64), nil
	}
	reposByOwner, respByOwner, errRepos := loadProjectReposByOwner(ctx, q, ownerIDs)
	keyAliasesByOwner, errAliases := loadProjectKeyAliasesByOwner(ctx, q, ownerIDs)
	forgeByOwner, errForge := loadProjectForgeAliasesByOwner(ctx, q, ownerIDs)
	presencesByOwner, errPresences := loadProjectPresencesByOwner(ctx, q, ownerIDs)

	for _, oid := range ownerIDs {
		indexes[oid] = domain.NewProjectIndex(
			reposByOwner[oid],
			keyAliasesByOwner[oid],
			forgeByOwner[oid],
			presencesByOwner[oid],
		)
	}
	return indexes, respByOwner, errors.Join(errRepos, errAliases, errForge, errPresences)
}

func loadProjectReposByOwner(ctx context.Context, q Querier, ownerIDs []int64) (map[int64][]domain.ProjectIndexRepo, map[int64]map[int64]int64, error) {
	respByOwner := make(map[int64]map[int64]int64, len(ownerIDs))
	reposByOwner := make(map[int64][]domain.ProjectIndexRepo, len(ownerIDs))
	rows, err := q.Query(ctx, `
		SELECT r.owner_user_id, r.id, r.canonical_key, r.display_name,
		       COALESCE(sv.title, ''), r.merged_into_id, r.responder_agent_id,
		       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC),
		       r.all_spaces
		FROM repositories r
		LEFT JOIN repository_sheet_versions sv
		       ON sv.repository_id = r.id
		      AND sv.version = r.current_version
		      AND r.current_version > 0
		WHERE r.owner_user_id = ANY($1::bigint[])
		ORDER BY r.id
	`, ownerIDs)
	if err != nil {
		return reposByOwner, respByOwner, fmt.Errorf("read project repositories: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			oid    int64
			r      domain.ProjectIndexRepo
			respID *int64
		)
		if err := rows.Scan(&oid, &r.ID, &r.CanonicalKey, &r.DisplayName, &r.SheetTitle, &r.MergedIntoID, &respID, &r.Spaces, &r.AllSpaces); err != nil {
			return reposByOwner, respByOwner, fmt.Errorf("scan project repository: %w", err)
		}
		reposByOwner[oid] = append(reposByOwner[oid], r)
		if respID != nil && *respID > 0 {
			if respByOwner[oid] == nil {
				respByOwner[oid] = make(map[int64]int64)
			}
			if _, exists := respByOwner[oid][*respID]; !exists {
				respByOwner[oid][*respID] = r.ID
			}
		}
	}
	if err := rows.Err(); err != nil {
		return reposByOwner, respByOwner, fmt.Errorf("read project repositories: %w", err)
	}
	return reposByOwner, respByOwner, nil
}

func loadProjectKeyAliasesByOwner(ctx context.Context, q Querier, ownerIDs []int64) (map[int64]map[string]int64, error) {
	keyAliasesByOwner := make(map[int64]map[string]int64, len(ownerIDs))
	rows, err := q.Query(ctx, `
		SELECT owner_user_id, alias_key, repository_id
		FROM repository_key_aliases
		WHERE owner_user_id = ANY($1::bigint[])
	`, ownerIDs)
	if err != nil {
		return keyAliasesByOwner, fmt.Errorf("read project key aliases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var oid, rid int64
		var k string
		if err := rows.Scan(&oid, &k, &rid); err != nil {
			return keyAliasesByOwner, fmt.Errorf("scan project key alias: %w", err)
		}
		if keyAliasesByOwner[oid] == nil {
			keyAliasesByOwner[oid] = make(map[string]int64)
		}
		keyAliasesByOwner[oid][k] = rid
	}
	if err := rows.Err(); err != nil {
		return keyAliasesByOwner, fmt.Errorf("read project key aliases: %w", err)
	}
	return keyAliasesByOwner, nil
}

func loadProjectForgeAliasesByOwner(ctx context.Context, q Querier, ownerIDs []int64) (map[int64]map[string]string, error) {
	forgeByOwner := make(map[int64]map[string]string, len(ownerIDs))
	rows, err := q.Query(ctx, `
		SELECT owner_user_id, alias_host, canonical_host
		FROM forge_aliases
		WHERE owner_user_id = ANY($1::bigint[])
		ORDER BY id
	`, ownerIDs)
	if err != nil {
		return forgeByOwner, fmt.Errorf("read forge aliases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var oid int64
		var a, c string
		if err := rows.Scan(&oid, &a, &c); err != nil {
			return forgeByOwner, fmt.Errorf("scan forge alias: %w", err)
		}
		if forgeByOwner[oid] == nil {
			forgeByOwner[oid] = make(map[string]string)
		}
		forgeByOwner[oid][a] = c
	}
	if err := rows.Err(); err != nil {
		return forgeByOwner, fmt.Errorf("read forge aliases: %w", err)
	}
	return forgeByOwner, nil
}

func loadProjectPresencesByOwner(ctx context.Context, q Querier, ownerIDs []int64) (map[int64][]domain.ProjectIndexPresence, error) {
	presencesByOwner := make(map[int64][]domain.ProjectIndexPresence, len(ownerIDs))
	rows, err := q.Query(ctx, `
		SELECT r.owner_user_id, p.repository_id, p.machine_id, p.path
		FROM repository_presences p
		JOIN repositories r ON r.id = p.repository_id
		WHERE r.owner_user_id = ANY($1::bigint[]) AND p.archived_at IS NULL
	`, ownerIDs)
	if err != nil {
		return presencesByOwner, fmt.Errorf("read repository presences: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var oid int64
		var p domain.ProjectIndexPresence
		if err := rows.Scan(&oid, &p.RepositoryID, &p.MachineID, &p.Path); err != nil {
			return presencesByOwner, fmt.Errorf("scan repository presence: %w", err)
		}
		presencesByOwner[oid] = append(presencesByOwner[oid], p)
	}
	if err := rows.Err(); err != nil {
		return presencesByOwner, fmt.Errorf("read repository presences: %w", err)
	}
	return presencesByOwner, nil
}

// lookupAgentAvailabilityRefs returns active "dispo:<id>" refs for agentIDs
// within teamID (if teamID > 0).
func lookupAgentAvailabilityRefs(ctx context.Context, q Querier, teamID int64, agentIDs []int64, now time.Time) map[int64]string {
	if teamID <= 0 {
		return map[int64]string{}
	}
	byTeam := lookupAgentAvailabilityRefsByTeams(ctx, q, []int64{teamID}, agentIDs, now)
	if out := byTeam[teamID]; out != nil {
		return out
	}
	return map[int64]string{}
}

// lookupAgentAvailabilityRefsByTeams returns active "dispo:<id>" refs keyed by
// teamID then agentID (lowest availability id wins per team and agent).
func lookupAgentAvailabilityRefsByTeams(ctx context.Context, q Querier, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string {
	out := make(map[int64]map[int64]string)
	uniqueTeams := dedupePositiveIDs(teamIDs)
	uniqueAgents := dedupePositiveIDs(agentIDs)
	if q == nil || len(uniqueTeams) == 0 || len(uniqueAgents) == 0 {
		return out
	}
	rows, err := q.Query(ctx, `
		SELECT team_id, agent_id, id
		FROM availabilities
		WHERE team_id = ANY($1::bigint[])
		  AND agent_id = ANY($2::bigint[])
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > $3)
		ORDER BY id ASC
	`, uniqueTeams, uniqueAgents, now)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var tid, aid, avID int64
		if rows.Scan(&tid, &aid, &avID) == nil {
			byAgent := out[tid]
			if byAgent == nil {
				byAgent = make(map[int64]string)
				out[tid] = byAgent
			}
			if _, ok := byAgent[aid]; !ok {
				byAgent[aid] = fmt.Sprintf("dispo:%d", avID)
			}
		}
	}
	return out
}

func dedupePositiveIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func dedupeStrings(vals []string) []string {
	seen := make(map[string]struct{}, len(vals))
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
