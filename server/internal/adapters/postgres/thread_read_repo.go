package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadReadRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) LoadVisibleThread(ctx context.Context, threadID, viewerUserID int64) (messagingports.VisibleThreadMeta, error) {
	var (
		m     messagingports.VisibleThreadMeta
		keyID *string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT t.id, t.subject, t.goal, t.content_key_id, t.state, t.scope, t.owner_user_id,
		       t.team_id, t.team_visibility, t.access, COALESCE(t.created_by, 0)
		FROM threads t
		WHERE t.id = $1
		  AND `+uiUserSeesThreadSQLParam("$2")+`
	`, threadID, viewerUserID).Scan(
		&m.ID, &m.Subject, &m.Goal, &keyID, &m.State, &m.Scope,
		&m.OwnerUserID, &m.TeamID, &m.TeamVisibility, &m.Access, &m.CreatedBy,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return messagingports.VisibleThreadMeta{}, domain.ErrNotFound
		}
		return messagingports.VisibleThreadMeta{}, fmt.Errorf("load thread %d: %w", threadID, err)
	}
	if m.Subject, err = r.crypto.readThreadText(m.ID, "subject", keyID, m.Subject); err != nil {
		return messagingports.VisibleThreadMeta{}, fmt.Errorf("open thread %d subject: %w", threadID, err)
	}
	if m.Goal, err = r.crypto.readOptionalThreadTextPtr(m.ID, "goal", keyID, m.Goal); err != nil {
		return messagingports.VisibleThreadMeta{}, fmt.Errorf("open thread %d goal: %w", threadID, err)
	}
	return m, nil
}
