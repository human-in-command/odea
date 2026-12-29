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
			&sr.Hibernated, &sr.HibernatedAt, &sr.SpawnParentCode, &handoffNote, &handoffKeyID, &handoffOwnerID, &sr.HandoffState,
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

// ListOverviewHumans returns human agents owned by userID.
func (r *UIRepo) ListOverviewHumans(ctx context.Context, userID int64) ([]uiports.UIOverviewHumanRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT a.id, a.agent_type, a.name, m.name, COALESCE(NULLIF(a.repo, ''), 'aucun'), a.last_seen_at
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE a.user_id = $1 AND a.agent_type = 'human'
		ORDER BY a.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview humans: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewHumanRow
	for rows.Next() {
		var (
			human     uiports.UIOverviewHumanRow
			agentType string
		)
		if err := rows.Scan(&human.AgentID, &agentType, &human.Name, &human.Machine, &human.Repo, &human.LastSeen); err == nil {
			human.Handle = domain.FormatAgentHandle(human.Name, human.Machine, agentType == domain.AgentTypeHuman)
			out = append(out, human)
		}
	}
	return out, nil
}

// ListOverviewHumanThreadCounts returns per-thread message counts for human agents in the window.
func (r *UIRepo) ListOverviewHumanThreadCounts(ctx context.Context, agentIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
				SELECT author_agent, thread_id,
				       COUNT(*) AS cnt,
				       COUNT(*) FILTER (WHERE created_at >= $3) AS recent_cnt
				FROM messages
				WHERE author_agent = ANY($1::bigint[]) AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
				  AND created_at >= $2
				GROUP BY author_agent, thread_id
				ORDER BY author_agent ASC, thread_id ASC
			`, agentIDs, windowStart, recentCutoff)
	if err != nil {
		return nil, fmt.Errorf("list overview human thread counts: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewAgentThreadCountRow
	for rows.Next() {
		var row uiports.UIOverviewAgentThreadCountRow
		if rows.Scan(&row.AgentID, &row.ThreadID, &row.Count, &row.Recent) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListOverviewActiveGuests returns active guest gateway rows in threads visible to userID.
func (r *UIRepo) ListOverviewActiveGuests(ctx context.Context, userID int64) ([]uiports.UIOverviewGuestRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT g.agent_id, a.name || '@' || m.name, a.name, m.name, g.name, g.thread_id,
		       a.last_seen_at, g.last_seen_at, g.previous_call_at, COALESCE(g.read_up_to, 0)
		FROM gateways g
		JOIN agents a ON a.id = g.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN threads t ON t.id = g.thread_id
		WHERE g.revoked_at IS NULL AND g.expires_at > now() AND g.activated_at IS NOT NULL
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY g.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview active guests: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewGuestRow
	for rows.Next() {
		var row uiports.UIOverviewGuestRow
		if err := rows.Scan(
			&row.AgentID, &row.Handle, &row.Name, &row.Machine, &row.DisplayName, &row.ThreadID,
			&row.AgentLastSeenAt, &row.GatewayLastSeenAt, &row.PreviousCallAt, &row.ReadUpTo,
		); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListHumanThreadParticipations returns current thread_participants pairs for human agentIDs.
func (r *UIRepo) ListHumanThreadParticipations(ctx context.Context, agentIDs []int64) ([]uiports.UIHumanThreadParticipation, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT agent_id, thread_id
		FROM thread_participants
		WHERE agent_id = ANY($1::bigint[])
	`, agentIDs)
	if err != nil {
		return nil, fmt.Errorf("list human thread participations: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIHumanThreadParticipation
	for rows.Next() {
		var p uiports.UIHumanThreadParticipation
		if rows.Scan(&p.AgentID, &p.ThreadID) == nil {
			out = append(out, p)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate human thread participations: %w", err)
	}
	return out, nil
}

// ListOverviewGuestVolumes returns message counts for (agent_id, thread_id) guest pairs in the window.
func (r *UIRepo) ListOverviewGuestVolumes(ctx context.Context, agentIDs, threadIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 || len(agentIDs) != len(threadIDs) {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.author_agent, m.thread_id,
		       COUNT(*),
		       COUNT(*) FILTER (WHERE m.created_at >= $4)
		FROM messages m
		JOIN unnest($1::bigint[], $2::bigint[]) AS g(agent_id, thread_id)
		  ON m.author_agent = g.agent_id AND m.thread_id = g.thread_id
		WHERE m.kind <> 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
		  AND m.created_at >= $3
		GROUP BY m.author_agent, m.thread_id
	`, agentIDs, threadIDs, windowStart, recentCutoff)
	if err != nil {
		return nil, fmt.Errorf("list overview guest volumes: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewAgentThreadCountRow
	for rows.Next() {
		var row uiports.UIOverviewAgentThreadCountRow
		if rows.Scan(&row.AgentID, &row.ThreadID, &row.Count, &row.Recent) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
