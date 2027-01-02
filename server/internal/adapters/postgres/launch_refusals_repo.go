package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ handoffports.LaunchRefusalRepository = (*OrchestrationRepo)(nil)
	_ launchports.LaunchRefusalRecorder    = (*OrchestrationRepo)(nil)
	_ uiports.LaunchRefusalRepository      = (*OrchestrationRepo)(nil)
)

func (r *OrchestrationRepo) RecordLaunchRefusal(ctx context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error) {
	if !refusal.Kind.Valid() || refusal.OwnerUserID <= 0 || refusal.MachineID <= 0 {
		return domain.LaunchRefusal{}, domain.ErrInvalidInput
	}
	now := refusal.OccurredAt.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	plainReason := domain.BoundLaunchRefusalReason(refusal.Reason)
	reasonCopy := plainReason
	sealedRow := ownerTextRow{
		ownerUserID: refusal.OwnerUserID,
		values:      []*string{&reasonCopy},
	}
	if err := sealOwnerTexts(r.crypto, launchRefusalTexts, &sealedRow); err != nil {
		return domain.LaunchRefusal{}, err
	}
	storedReason := ""
	if sealedRow.values[0] != nil {
		storedReason = *sealedRow.values[0]
	}
	triedTools := normalizeTriedToolsForDB(refusal.TriedTools)
	repo := strings.TrimSpace(refusal.Repo)
	reasonCode := strings.TrimSpace(refusal.ReasonCode)

	var out domain.LaunchRefusal
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		existingID, found, findErr := findUnseenLaunchRefusalForUpdate(txCtx, querier, refusal, repo)
		if findErr != nil {
			return findErr
		}
		out = refusal
		out.Repo = repo
		out.ReasonCode = reasonCode
		out.Reason = plainReason
		out.TriedTools = triedTools
		out.OccurredAt = now
		if found {
			return querier.QueryRow(txCtx, `
				UPDATE launch_refusals
				SET action_id = COALESCE($2, action_id),
				    thread_id = COALESCE($3, thread_id),
				    repo = CASE WHEN $4 <> '' THEN $4 ELSE repo END,
				    reason_code = $5,
				    reason = $6,
				    tried_tools = $7,
				    content_key_id = $8,
				    occurred_at = $9
				WHERE id = $1
				RETURNING id, occurred_at
			`, existingID, refusal.ActionID, refusal.ThreadID, repo, reasonCode, storedReason, triedTools, sealedRow.keyID, now).
				Scan(&out.ID, &out.OccurredAt)
		}
		return querier.QueryRow(txCtx, `
			INSERT INTO launch_refusals (
				owner_user_id, kind, machine_id, session_id, handoff_id, action_id, thread_id,
				repo, reason_code, reason, tried_tools, content_key_id, occurred_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING id, occurred_at
		`, refusal.OwnerUserID, string(refusal.Kind), refusal.MachineID,
			refusal.SessionID, refusal.HandoffID, refusal.ActionID, refusal.ThreadID,
			repo, reasonCode, storedReason, triedTools, sealedRow.keyID, now).
			Scan(&out.ID, &out.OccurredAt)
	})
	if err != nil {
		return domain.LaunchRefusal{}, fmt.Errorf("record launch refusal: %w", err)
	}
	return out, nil
}

func findUnseenLaunchRefusalForUpdate(ctx context.Context, querier Querier, refusal domain.LaunchRefusal, repo string) (int64, bool, error) {
	var (
		query string
		args  []any
	)
	switch {
	case refusal.HandoffID != nil && *refusal.HandoffID > 0:
		query = `
			SELECT id FROM launch_refusals
			WHERE owner_user_id = $1 AND kind = $2 AND handoff_id = $3 AND seen_at IS NULL
			ORDER BY id DESC LIMIT 1 FOR UPDATE
		`
		args = []any{refusal.OwnerUserID, string(refusal.Kind), *refusal.HandoffID}
	case refusal.SessionID != nil && *refusal.SessionID > 0:
		query = `
			SELECT id FROM launch_refusals
			WHERE owner_user_id = $1 AND kind = $2 AND handoff_id IS NULL AND session_id = $3 AND seen_at IS NULL
			ORDER BY id DESC LIMIT 1 FOR UPDATE
		`
		args = []any{refusal.OwnerUserID, string(refusal.Kind), *refusal.SessionID}
	default:
		query = `
			SELECT id FROM launch_refusals
			WHERE owner_user_id = $1 AND kind = $2 AND handoff_id IS NULL AND session_id IS NULL
			  AND machine_id = $3 AND thread_id IS NOT DISTINCT FROM $4 AND repo = $5 AND seen_at IS NULL
			ORDER BY id DESC LIMIT 1 FOR UPDATE
		`
		args = []any{refusal.OwnerUserID, string(refusal.Kind), refusal.MachineID, refusal.ThreadID, repo}
	}
	var id int64
	err := querier.QueryRow(ctx, query, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

func (r *OrchestrationRepo) MarkLaunchRefusalSeen(ctx context.Context, ownerUserID, refusalID int64, seenAt time.Time) (domain.LaunchRefusal, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		out      domain.LaunchRefusal
		kindStr  string
		stored   string
		keyID    *string
		triedArr []string
	)
	err := querier.QueryRow(ctx, `
		UPDATE launch_refusals
		SET seen_at = COALESCE(seen_at, $3)
		WHERE id = $1 AND owner_user_id = $2
		RETURNING id, owner_user_id, kind, machine_id, session_id, handoff_id, action_id, thread_id,
		          repo, reason_code, reason, tried_tools, content_key_id, occurred_at, seen_at
	`, refusalID, ownerUserID, seenAt.UTC()).Scan(
		&out.ID, &out.OwnerUserID, &kindStr, &out.MachineID, &out.SessionID,
		&out.HandoffID, &out.ActionID, &out.ThreadID, &out.Repo, &out.ReasonCode,
		&stored, &triedArr, &keyID, &out.OccurredAt, &out.SeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LaunchRefusal{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.LaunchRefusal{}, fmt.Errorf("mark launch refusal %d seen: %w", refusalID, err)
	}
	out.Kind = domain.LaunchRefusalKind(kindStr)
	out.TriedTools = triedArr
	reasonPtr := &stored
	openRow := ownerTextRow{
		id:          out.ID,
		ownerUserID: out.OwnerUserID,
		keyID:       keyID,
		values:      []*string{reasonPtr},
	}
	if err := openOwnerTexts(r.crypto, launchRefusalTexts, &openRow); err != nil {
		return domain.LaunchRefusal{}, err
	}
	if openRow.values[0] != nil {
		out.Reason = *openRow.values[0]
	}
	return out, nil
}

func (r *OrchestrationRepo) ResolveLaunchRefusalsForHandoff(ctx context.Context, handoffID int64, seenAt time.Time) error {
	if handoffID <= 0 {
		return nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	_, err := querier.Exec(ctx, `
		UPDATE launch_refusals
		SET seen_at = $2
		WHERE handoff_id = $1 AND seen_at IS NULL
	`, handoffID, seenAt.UTC())
	if err != nil {
		return fmt.Errorf("resolve launch refusals for handoff %d: %w", handoffID, err)
	}
	return nil
}

func (r *OrchestrationRepo) ResolveLaunchRefusalsForSession(ctx context.Context, sessionID int64, seenAt time.Time) error {
	if sessionID <= 0 {
		return nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	_, err := querier.Exec(ctx, `
		UPDATE launch_refusals
		SET seen_at = $2
		WHERE session_id = $1 AND seen_at IS NULL
	`, sessionID, seenAt.UTC())
	if err != nil {
		return fmt.Errorf("resolve launch refusals for session %d: %w", sessionID, err)
	}
	return nil
}

func normalizeTriedToolsForDB(tools []string) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = domain.AppendTriedTool(out, t)
	}
	return out
}
