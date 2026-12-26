package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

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

const projectIndexByOwnersSQL = `
	SELECT 'repo'::text AS kind,
	       r.owner_user_id,
	       r.id AS sort_id,
	       r.id AS id_val,
	       r.canonical_key AS s1,
	       r.display_name AS s2,
	       COALESCE(sv.title, '') AS s3,
	       r.merged_into_id AS opt1,
	       r.responder_agent_id AS opt2,
	       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC) AS spaces,
	       r.all_spaces
	FROM repositories r
	LEFT JOIN repository_sheet_versions sv
	       ON sv.repository_id = r.id
	      AND sv.version = r.current_version
	      AND r.current_version > 0
	WHERE r.owner_user_id = ANY($1::bigint[])
	UNION ALL
	SELECT 'key_alias'::text, owner_user_id, 0::bigint, repository_id,
	       alias_key, '', '', NULL::bigint, NULL::bigint, '{}'::text[], FALSE
	FROM repository_key_aliases
	WHERE owner_user_id = ANY($1::bigint[])
	UNION ALL
	SELECT 'forge_alias'::text, owner_user_id, id, 0::bigint,
	       alias_host, canonical_host, '', NULL::bigint, NULL::bigint, '{}'::text[], FALSE
	FROM forge_aliases
	WHERE owner_user_id = ANY($1::bigint[])
	UNION ALL
	SELECT 'presence'::text, r.owner_user_id, 0::bigint, p.repository_id,
	       p.path, '', '', p.machine_id, NULL::bigint, '{}'::text[], FALSE
	FROM repository_presences p
	JOIN repositories r ON r.id = p.repository_id
	WHERE r.owner_user_id = ANY($1::bigint[]) AND p.archived_at IS NULL
	ORDER BY kind, sort_id
`

type projectIndexAccumulator struct {
	reposByOwner      map[int64][]domain.ProjectIndexRepo
	respByOwner       map[int64]map[int64]int64
	keyAliasesByOwner map[int64]map[string]int64
	forgeByOwner      map[int64]map[string]string
	presencesByOwner  map[int64][]domain.ProjectIndexPresence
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
	acc := projectIndexAccumulator{
		reposByOwner:      make(map[int64][]domain.ProjectIndexRepo, len(ownerIDs)),
		respByOwner:       make(map[int64]map[int64]int64, len(ownerIDs)),
		keyAliasesByOwner: make(map[int64]map[string]int64, len(ownerIDs)),
		forgeByOwner:      make(map[int64]map[string]string, len(ownerIDs)),
		presencesByOwner:  make(map[int64][]domain.ProjectIndexPresence, len(ownerIDs)),
	}
	rows, err := q.Query(ctx, projectIndexByOwnersSQL, ownerIDs)
	if err != nil {
		for _, oid := range ownerIDs {
			indexes[oid] = domain.NewProjectIndex(nil, nil, nil, nil)
		}
		return indexes, acc.respByOwner, fmt.Errorf("read project index: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := scanProjectIndexRow(rows, &acc); err != nil {
			for _, oid := range ownerIDs {
				indexes[oid] = domain.NewProjectIndex(nil, nil, nil, nil)
			}
			return indexes, make(map[int64]map[int64]int64), err
		}
	}
	if err := rows.Err(); err != nil {
		for _, oid := range ownerIDs {
			indexes[oid] = domain.NewProjectIndex(nil, nil, nil, nil)
		}
		return indexes, make(map[int64]map[int64]int64), fmt.Errorf("read project index: %w", err)
	}
	for _, oid := range ownerIDs {
		indexes[oid] = domain.NewProjectIndex(
			acc.reposByOwner[oid],
			acc.keyAliasesByOwner[oid],
			acc.forgeByOwner[oid],
			acc.presencesByOwner[oid],
		)
	}
	return indexes, acc.respByOwner, nil
}

func scanProjectIndexRow(rows pgx.Rows, acc *projectIndexAccumulator) error {
	var (
		kind, s1, s2, s3 string
		oid, sortID, id  int64
		opt1, opt2       *int64
		spaces           []string
		allSpaces        bool
	)
	if err := rows.Scan(&kind, &oid, &sortID, &id, &s1, &s2, &s3, &opt1, &opt2, &spaces, &allSpaces); err != nil {
		return fmt.Errorf("scan project index row: %w", err)
	}
	switch kind {
	case "repo":
		acc.reposByOwner[oid] = append(acc.reposByOwner[oid], domain.ProjectIndexRepo{
			ID:           id,
			CanonicalKey: s1,
			DisplayName:  s2,
			SheetTitle:   s3,
			MergedIntoID: opt1,
			Spaces:       spaces,
			AllSpaces:    allSpaces,
		})
		if opt2 != nil && *opt2 > 0 {
			if acc.respByOwner[oid] == nil {
				acc.respByOwner[oid] = make(map[int64]int64)
			}
			if _, exists := acc.respByOwner[oid][*opt2]; !exists {
				acc.respByOwner[oid][*opt2] = id
			}
		}
	case "key_alias":
		if acc.keyAliasesByOwner[oid] == nil {
			acc.keyAliasesByOwner[oid] = make(map[string]int64)
		}
		acc.keyAliasesByOwner[oid][s1] = id
	case "forge_alias":
		if acc.forgeByOwner[oid] == nil {
			acc.forgeByOwner[oid] = make(map[string]string)
		}
		acc.forgeByOwner[oid][s1] = s2
	case "presence":
		if opt1 != nil {
			acc.presencesByOwner[oid] = append(acc.presencesByOwner[oid], domain.ProjectIndexPresence{
				RepositoryID: id,
				MachineID:    *opt1,
				Path:         s1,
			})
		}
	}
	return nil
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
