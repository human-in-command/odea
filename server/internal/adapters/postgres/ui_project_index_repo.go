package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIProjectIndexRepository = (*UIRepo)(nil)

// sessionProjectColumnsSQL / sessionProjectJoinsSQL select, for a session `s`, the project
// fields of a session and the owner of its machine.
const sessionProjectColumnsSQL = `
	s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
	COALESCE(spa.repo, ''), spa.machine_id, spm.owner_user_id`

const sessionProjectJoinsSQL = `
	JOIN agents spa ON spa.id = s.agent_id
	JOIN machines spm ON spm.id = spa.machine_id`

func (r *UIRepo) ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]uiports.SessionProjectRow, error) {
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
	var out []uiports.SessionProjectRow
	for rows.Next() {
		var row uiports.SessionProjectRow
		in := &row.Input
		if rows.Scan(&row.SessionID, &in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD,
			&in.AgentRepo, &in.MachineID, &row.MachineOwner) != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// LoadProjectIndex loads the user's project index. A failed read returns its error with an
// empty index, never a partial one.
func (r *UIRepo) LoadProjectIndex(ctx context.Context, userID int64) (*domain.ProjectIndex, error) {
	if userID <= 0 {
		return domain.NewProjectIndex(nil, nil, nil, nil), nil
	}
	indexes, _, err := loadProjectIndexesByOwnersChecked(ctx, r.q(ctx), []int64{userID})
	if err != nil {
		return domain.NewProjectIndex(nil, nil, nil, nil), fmt.Errorf("load project index: %w", err)
	}
	if idx := indexes[userID]; idx != nil {
		return idx, nil
	}
	return domain.NewProjectIndex(nil, nil, nil, nil), nil
}
