package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var _ ports.UIProjectIndexRepository = (*UIRepo)(nil)

// sessionProjectColumnsSQL / sessionProjectJoinsSQL select, for a session `s`, the project
// fields of a session and the owner of its machine.
const sessionProjectColumnsSQL = `
	s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
	COALESCE(spa.repo, ''), spa.machine_id, spm.owner_user_id`

const sessionProjectJoinsSQL = `
	JOIN agents spa ON spa.id = s.agent_id
	JOIN machines spm ON spm.id = spa.machine_id`

func (r *UIRepo) ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionProjectRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, `+sessionProjectColumnsSQL+`
		FROM sessions s
		`+sessionProjectJoinsSQL+`
		WHERE s.id = ANY($1::bigint[])
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list session project rows: %w", err)
	}
	defer rows.Close()
	var out []ports.SessionProjectRow
	for rows.Next() {
		var row ports.SessionProjectRow
		in := &row.Input
		if rows.Scan(&row.SessionID, &in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD,
			&in.AgentRepo, &in.MachineID, &row.MachineOwner) != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (r *UIRepo) LoadProjectIndex(ctx context.Context, userID int64) *domain.ProjectIndex {
	var repos []domain.ProjectIndexRepo
	keyAliases := map[string]int64{}
	forge := map[string]string{}
	var presences []domain.ProjectIndexPresence
	if userID <= 0 {
		return domain.NewProjectIndex(nil, nil, nil, nil)
	}
	q := r.q(ctx)
	if rows, err := q.Query(ctx, `
		SELECT r.id, r.canonical_key, r.display_name, COALESCE(sv.title, ''), r.merged_into_id,
		       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC),
		       r.all_spaces
		FROM repositories r
		LEFT JOIN repository_sheet_versions sv
		       ON sv.repository_id = r.id
		      AND sv.version = r.current_version
		      AND r.current_version > 0
		WHERE r.owner_user_id = $1 ORDER BY r.id`, userID); err == nil {
		for rows.Next() {
			var repo domain.ProjectIndexRepo
			if rows.Scan(&repo.ID, &repo.CanonicalKey, &repo.DisplayName, &repo.SheetTitle, &repo.MergedIntoID, &repo.Spaces, &repo.AllSpaces) == nil {
				repos = append(repos, repo)
			}
		}
		rows.Close()
	}
	if rows, err := q.Query(ctx, `
		SELECT alias_key, repository_id FROM repository_key_aliases WHERE owner_user_id = $1`, userID); err == nil {
		for rows.Next() {
			var k string
			var id int64
			if rows.Scan(&k, &id) == nil {
				keyAliases[k] = id
			}
		}
		rows.Close()
	}
	if rows, err := q.Query(ctx, `
		SELECT alias_host, canonical_host FROM forge_aliases WHERE owner_user_id = $1 ORDER BY id`, userID); err == nil {
		for rows.Next() {
			var a, c string
			if rows.Scan(&a, &c) == nil {
				forge[a] = c
			}
		}
		rows.Close()
	}
	if rows, err := q.Query(ctx, `
		SELECT p.repository_id, p.machine_id, p.path
		FROM repository_presences p
		JOIN repositories r ON r.id = p.repository_id
		WHERE r.owner_user_id = $1 AND p.archived_at IS NULL`, userID); err == nil {
		for rows.Next() {
			var p domain.ProjectIndexPresence
			if rows.Scan(&p.RepositoryID, &p.MachineID, &p.Path) == nil {
				presences = append(presences, p)
			}
		}
		rows.Close()
	}
	return domain.NewProjectIndex(repos, keyAliases, forge, presences)
}
