package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

var _ orchestrationports.RoutingRepository = (*OrchestrationRepo)(nil)

func (r *OrchestrationRepo) FindActiveOwnedMachineIDByName(ctx context.Context, ownerUserID int64, name string) (int64, error) {
	var id int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
			SELECT id FROM machines
			WHERE LOWER(name) = LOWER($1)
			  AND merged_into_machine_id IS NULL
			  AND retired_at IS NULL
			  AND owner_user_id = $2
			LIMIT 1
		`, name, ownerUserID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	return id, err
}

func (r *OrchestrationRepo) ListSessionPathCandidates(ctx context.Context, ownerUserID int64, code, handle string) ([]orchestrationports.SessionPathCandidateRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT s.id, a.name || '@' || m.name, s.code, COALESCE(s.role, ''),
			       LOWER(s.code) = LOWER($2), s.ended_at IS NULL
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE m.owner_user_id = $1
			  AND (
				LOWER(s.code) = LOWER($2)
				OR ($3::text = '' AND s.ended_at IS NULL AND LOWER(COALESCE(s.role, '')) = LOWER($2))
			  )
			ORDER BY (s.ended_at IS NULL) DESC, s.started_at DESC, s.id DESC
		`, ownerUserID, code, handle)
	if err != nil {
		return nil, fmt.Errorf("resolve session %q: %w", code, err)
	}
	defer rows.Close()
	var out []orchestrationports.SessionPathCandidateRow
	for rows.Next() {
		var c orchestrationports.SessionPathCandidateRow
		if err := rows.Scan(&c.ID, &c.Handle, &c.Code, &c.Role, &c.ByCode, &c.IsLive); err != nil {
			return nil, fmt.Errorf("scan session candidate: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session candidates: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) UpdateMachineDeclaration(ctx context.Context, machineID int64, capabilities, system []byte) error {
	var sysParam any
	if system != nil {
		sysParam = system
	}
	_, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
			UPDATE machines
			SET capabilities = $2::jsonb,
			    system = COALESCE($3::jsonb, system)
			WHERE id = $1
		`, machineID, capabilities, sysParam)
	return err
}

func (r *OrchestrationRepo) GetThreadSubject(ctx context.Context, threadID int64) (string, error) {
	var (
		subject string
		keyID   *string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT subject, content_key_id FROM threads WHERE id = $1`, threadID).Scan(&subject, &keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return r.crypto.readThreadText(threadID, "subject", keyID, subject)
}

// SessionHasWritten reports whether a session has written a message.
func (r *OrchestrationRepo) SessionHasWritten(ctx context.Context, sessionID int64) (bool, error) {
	query := QuerierFromContext(ctx, r.pool)
	var written bool
	if err := query.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM messages WHERE author_session = $1 AND kind <> 'system')
	`, sessionID).Scan(&written); err != nil {
		return false, fmt.Errorf("messages of session %d: %w", sessionID, err)
	}
	return written, nil
}
