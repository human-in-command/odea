package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
)

var (
	_ uiports.UIOverviewSessionsRepository = (*UIRepo)(nil)
	_ uiports.UIOverviewActorsRepository   = (*UIRepo)(nil)
)

// GetOverviewFirstMessageAt returns the timestamp of the earliest non-system message visible to userID.
func (r *UIRepo) GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error) {
	var firstMsg *time.Time
	err := r.q(ctx).QueryRow(ctx, `
			SELECT MIN(m.created_at)
			FROM messages m
			JOIN threads t ON t.id = m.thread_id
			WHERE m.kind <> 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
			  AND `+uiUserSeesThreadSQL+`
		`, userID).Scan(&firstMsg)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get overview first message at: %w", err)
	}
	return firstMsg, nil
}

// ListOverviewWindowSeriesBuckets returns per-bucket non-system message counts for the overview timeline.
func (r *UIRepo) ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]uiports.UIOverviewSeriesBucket, error) {
	rows, err := r.q(ctx).Query(ctx, `
	SELECT LEAST($3::int - 1, GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (m.created_at - $2::timestamptz)) / ($4::double precision * 60.0))::int)) AS bucket,
	       COUNT(*)
	FROM messages m
	JOIN threads t ON t.id = m.thread_id
	WHERE m.kind <> 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
	  AND m.created_at >= $2
	  AND `+uiUserSeesThreadSQL+`
	GROUP BY 1
`, userID, windowStart, buckets, bucketMin)
	if err != nil {
		return nil, fmt.Errorf("list overview window series buckets: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewSeriesBucket
	for rows.Next() {
		var b uiports.UIOverviewSeriesBucket
		if err := rows.Scan(&b.Bucket, &b.Count); err == nil {
			out = append(out, b)
		}
	}
	return out, nil
}

// ListRepoColorSlots returns repository color slots and optional custom colors owned by userID.
func (r *UIRepo) ListRepoColorSlots(ctx context.Context, userID int64) ([]uiports.UIRepoColorSlot, error) {
	rows, err := r.q(ctx).Query(ctx, `SELECT repo, slot, color FROM repo_colors WHERE owner_user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("list repo color slots: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIRepoColorSlot
	for rows.Next() {
		var s uiports.UIRepoColorSlot
		if err := rows.Scan(&s.Repo, &s.Slot, &s.Color); err == nil {
			out = append(out, s)
		}
	}
	return out, nil
}

// ListOverviewSessions returns the visible session rows for the Network overview window.
func (r *UIRepo) ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]uiports.UIOverviewSessionRow, error) {
	cache := reqcache.SessionExtrasFrom(ctx)
	withExtras := cache != nil
	rows, err := r.q(ctx).Query(ctx, uiOverviewSessionsSelectSQL(withExtras), userID, now, presenceCut, windowStart, allTime)
	if err != nil {
		return nil, fmt.Errorf("list overview sessions: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewSessionRow
	for rows.Next() {
		var (
			sr             uiports.UIOverviewSessionRow
			wakeMode       string
			accountType    string
			promptCacheTTL string
			handoffNote    *string
			handoffKeyID   *string
			handoffOwnerID int64
			extraRepoID    *int64
			extraRemote    string
			extraRepoRoot  string
			extraCWD       string
			extraAgRepo    string
			extraParams    []byte
		)
		dest := []any{
			&sr.ID, &sr.AgentID, &sr.MachineID, &sr.OwnerUserID, &sr.OwnerDisplayName,
			&sr.Code, &sr.Role, &sr.AgentName, &sr.Repo, &sr.AgentType,
			&sr.StartedAt, &sr.EndedAt, &sr.LastSeenAt,
			&wakeMode, &sr.Model, &sr.Reasoning, &sr.DeliveryBlocked,
			&sr.Deliverer, &sr.DelivererAt, &sr.HeartbeatAt,
			&sr.ContextUsed, &sr.ContextMax, &sr.MetricNature, &sr.MetricState, &sr.MetricReason, &sr.MeasuredAt, &sr.MeasuredFor,
			&sr.RelaunchOf, &sr.Machine, &sr.ToolAccountID, &sr.AccountProvider, &sr.AccountLabel,
			&sr.Hibernated, &sr.HibernatedAt, &sr.SpawnParentCode, &sr.SpawnParentID, &handoffNote, &handoffKeyID, &handoffOwnerID, &sr.HandoffState,
			&accountType, &promptCacheTTL, &sr.LastCacheWrite5m, &sr.LastCacheWrite1h,
		}
		if withExtras {
			dest = append(dest, &extraRepoID, &extraRemote, &extraRepoRoot, &extraCWD, &extraAgRepo, &extraParams)
		}
		if err := rows.Scan(dest...); err == nil {
			sr.Handle = domain.FormatAgentHandle(sr.AgentName, sr.Machine, sr.AgentType == domain.AgentTypeHuman)
			sr.WakeMode = domain.WakeMode(wakeMode)
			sr.AccountType = domain.ToolAccountType(accountType)
			sr.PromptCacheTTL = domain.CacheWriteTTL(promptCacheTTL)
			if handoffNote != nil {
				if handoffNote, err = r.crypto.openHandoffOptText(handoffOwnerID, "handoff_note", handoffKeyID, handoffNote); err != nil {
					return nil, fmt.Errorf("open overview session %d handoff note: %w", sr.ID, err)
				}
				n := utf8.RuneCountInString(*handoffNote)
				sr.HandoffNoteChars = &n
			}
			out = append(out, sr)
			if cache != nil {
				cache.Put(sr.ID, reqcache.SessionExtra{
					Input: domain.SessionProjectInput{
						RepositoryID: extraRepoID,
						Remote:       extraRemote,
						RepoRoot:     extraRepoRoot,
						CWD:          extraCWD,
						AgentRepo:    extraAgRepo,
						MachineID:    sr.MachineID,
					},
					MachineOwner: sr.OwnerUserID,
					Parameters:   extraParams,
					Found:        true,
				})
			}
		}
	}
	return out, nil
}

// ListOverviewSessionAncestors returns the recursive relaunch_of lineage for sessionIDs.
func (r *UIRepo) ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
			WITH RECURSIVE anc AS (
				SELECT id, code, relaunch_of FROM sessions WHERE id = ANY($1::bigint[])
				UNION
				SELECT p.id, p.code, p.relaunch_of FROM sessions p JOIN anc a ON p.id = a.relaunch_of
			)
			SELECT id, code, relaunch_of FROM anc
		`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview session ancestors: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewSessionAncestor
	for rows.Next() {
		var a uiports.UIOverviewSessionAncestor
		if rows.Scan(&a.ID, &a.Code, &a.RelaunchOf) == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

// ListOverviewSessionThreadCounts returns per-session message counts in threads visible to userID.
func (r *UIRepo) ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
			WITH counts AS (
				SELECT m.author_session, m.thread_id,
				       COUNT(*) AS cnt,
				       COUNT(*) FILTER (WHERE m.created_at >= $4) AS recent_cnt
				FROM messages m
				WHERE m.author_session = ANY($1::bigint[]) AND m.kind != 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
				  AND ($5::boolean OR m.created_at >= $2)
				GROUP BY m.author_session, m.thread_id
			)
			SELECT c.author_session, c.thread_id, c.cnt, c.recent_cnt
			FROM counts c
			JOIN threads t ON t.id = c.thread_id
			WHERE `+uiUserSeesThreadUserParamSQL("$3")+`
			ORDER BY c.author_session ASC, c.thread_id ASC
		`, sessionIDs, windowStart, userID, recentCutoff, allTime)
	if err != nil {
		return nil, fmt.Errorf("list overview session thread counts: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewSessionThreadCountRow
	for rows.Next() {
		var row uiports.UIOverviewSessionThreadCountRow
		if rows.Scan(&row.SessionID, &row.ThreadID, &row.Count, &row.Recent) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
