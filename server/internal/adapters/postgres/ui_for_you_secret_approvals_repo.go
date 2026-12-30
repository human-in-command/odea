package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouSecretApprovalRepository = (*UIRepo)(nil)

const forYouSecretApprovalsSQL = `
	SELECT ap.secret_id, sec.thread_id, t.subject, t.content_key_id, sec.note, sec.content_key_id,
	       sa.name || COALESCE('@' || sm.name, ''), sender.code, sender.role,
	       recipient.id, ra.name || COALESCE('@' || rm.name, ''), recipient.adapter, ra.agent_type,
	       COALESCE(owner.id, 0), COALESCE(NULLIF(owner.display_name, ''), owner.login, ''),
	       ARRAY(
	           SELECT tm.name FROM availabilities av JOIN teams tm ON tm.id = av.team_id
	           WHERE av.liaison_session_id = recipient.id AND av.revoked_at IS NULL
	             AND (av.expires_at IS NULL OR av.expires_at > $2)
	           ORDER BY tm.name
	       ),
	       ap.created_at, sec.expires_at
	FROM secret_share_approvals ap
	JOIN secrets sec ON sec.id = ap.secret_id
	JOIN threads t ON t.id = sec.thread_id
	JOIN sessions sender ON sender.id = ap.sender_session_id
	JOIN agents sa ON sa.id = sender.agent_id
	LEFT JOIN machines sm ON sm.id = sa.machine_id
	JOIN sessions recipient ON recipient.id = ap.recipient_session_id
	JOIN agents ra ON ra.id = recipient.agent_id
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN users owner ON owner.id = COALESCE(ra.user_id, rm.owner_user_id)
	WHERE ap.owner_user_id = $1
	  AND ap.state = 'pending'
	  AND sec.expires_at > $2
	  AND recipient.ended_at IS NULL
	ORDER BY sec.expires_at, ap.secret_id
	LIMIT 50
`

func (u *UIRepo) ListForYouSecretApprovals(ctx context.Context, ownerUserID int64, now time.Time) ([]uiports.UIForYouSecretApprovalRow, error) {
	rows, err := QuerierFromContext(ctx, u.pool).Query(ctx, forYouSecretApprovalsSQL, ownerUserID, now)
	if err != nil {
		return nil, fmt.Errorf("list for you secret approvals: %w", err)
	}
	defer rows.Close()
	out := []uiports.UIForYouSecretApprovalRow{}
	for rows.Next() {
		var row uiports.UIForYouSecretApprovalRow
		var subject string
		var subjectKeyID, note, noteKeyID *string
		if err := rows.Scan(&row.SecretID, &row.ThreadID, &subject, &subjectKeyID, &note, &noteKeyID,
			&row.SenderHandle, &row.SenderSessionCode, &row.SenderRole,
			&row.RecipientSessionID, &row.RecipientHandle, &row.RecipientAdapter, &row.RecipientAgentType,
			&row.RecipientOwnerID, &row.RecipientOwner, &row.RecipientTeams, &row.RequestedAt, &row.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan for you secret approval: %w", err)
		}
		if row.ThreadSubject, err = u.crypto.readThreadText(row.ThreadID, "subject", subjectKeyID, subject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		if row.Label, err = u.crypto.readOptionalContentText(domain.ThreadContentScope("secrets", "note", row.ThreadID), noteKeyID, note); err != nil {
			return nil, fmt.Errorf("open secret %d note: %w", row.SecretID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate for you secret approvals: %w", err)
	}
	return out, nil
}
