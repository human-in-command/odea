package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var _ ports.ThreadReadRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) LoadVisibleThread(ctx context.Context, threadID, viewerUserID int64) (ports.VisibleThreadMeta, error) {
	var m ports.VisibleThreadMeta
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT t.id, t.subject, t.goal, t.state, t.scope, t.owner_user_id,
		       t.team_id, t.team_visibility, t.access, t.created_by
		FROM threads t
		WHERE t.id = $1
		  AND `+uiUserSeesThreadSQLParam("$2")+`
	`, threadID, viewerUserID).Scan(
		&m.ID, &m.Subject, &m.Goal, &m.State, &m.Scope,
		&m.OwnerUserID, &m.TeamID, &m.TeamVisibility, &m.Access, &m.CreatedBy,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.VisibleThreadMeta{}, domain.ErrNotFound
		}
		return ports.VisibleThreadMeta{}, fmt.Errorf("load thread %d: %w", threadID, err)
	}
	return m, nil
}
