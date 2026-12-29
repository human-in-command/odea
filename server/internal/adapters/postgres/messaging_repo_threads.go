package postgres

// MessagingRepo threads: creation, listing scopes, state transitions, goal and
// creator transfer.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
	"strings"
	"time"
)

func (r *MessagingRepo) CreateThread(ctx context.Context, t domain.Thread) (domain.Thread, error) {
	q := QuerierFromContext(ctx, r.pool)
	threadType := t.Type
	if threadType == "" {
		threadType = "closed"
	}
	state := t.State
	if state == "" {
		state = domain.ThreadStateOpen
	}
	mandateMode := t.MandateMode
	if mandateMode == "" {
		mandateMode = "floating"
	}
	teamVis := t.TeamVisibility
	if teamVis == "" {
		teamVis = "team"
	}
	access := t.Access
	if access == "" {
		access = domain.ThreadAccessInvitation
	}
	var (
		goalReviewedAtParam any
		goalReviewedByParam any
	)
	if t.Goal != "" {
		if t.GoalReviewedAt != nil && !t.GoalReviewedAt.IsZero() {
			goalReviewedAtParam = t.GoalReviewedAt.UTC()
		} else if !t.CreatedAt.IsZero() {
			goalReviewedAtParam = t.CreatedAt.UTC()
		}
		if strings.TrimSpace(t.GoalReviewedBy) != "" {
			goalReviewedByParam = strings.TrimSpace(t.GoalReviewedBy)
		}
	}

	threadID, err := nextThreadID(ctx, q)
	if err != nil {
		return domain.Thread{}, err
	}
	sealed, err := r.crypto.sealThreadFields(
		threadID, t.OwnerUserID, t.TeamID,
		t.Subject, nonEmptyStringPtr(t.Goal), nil, nonEmptyStringPtr(t.HumanQuote),
	)
	if err != nil {
		return domain.Thread{}, err
	}

	row := q.QueryRow(ctx, `
		INSERT INTO threads (
			id, type, subject, created_by, created_session, created_at,
			state, last_activity_at, mandate_mode, mandate_holder, mandate_since, mandate_session,
			refers_to, human_quote, goal, goal_reviewed_at, goal_reviewed_by,
			scope, owner_user_id, team_id, team_visibility,
			access, creator_absent, content_key_id, search_marks
		)
		OVERRIDING SYSTEM VALUE
		VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $6, $8, $9, $10, $11,
			$12, $13, $14, $15, $16,
			$17, $18, $19, $20,
			$21, $22, $23, $24
		)
		RETURNING `+threadColumns,
		threadID, threadType, sealed.subject, t.CreatedBy, t.CreatedSession, t.CreatedAt,
		state, mandateMode, t.MandateHolder, t.MandateSince, t.MandateSession,
		t.RefersTo, sealed.humanQuote, sealed.goal, goalReviewedAtParam, goalReviewedByParam,
		t.Scope, t.OwnerUserID, t.TeamID, teamVis,
		access, t.CreatorAbsent, sealed.keyID, sealed.searchMarks,
	)
	return r.scanThread(row)
}

func (r *MessagingRepo) GetThread(ctx context.Context, threadID int64) (domain.Thread, error) {
	q := QuerierFromContext(ctx, r.pool)
	return r.scanThread(q.QueryRow(ctx, `SELECT `+threadColumns+` FROM threads WHERE id = $1`, threadID))
}

// OpenedWithoutCreator reports whether the opening event of the thread says it was
// opened for others, its creator not entering it.
func (r *MessagingRepo) OpenedWithoutCreator(ctx context.Context, threadID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var opened bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM messages
			WHERE thread_id = $1 AND event = 'opened' AND event_data->>'outside' = 'true'
		)`, threadID).Scan(&opened)
	return opened, err
}

func (r *MessagingRepo) LockThread(ctx context.Context, threadID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	var lockedID int64
	if err := q.QueryRow(ctx, `SELECT id FROM threads WHERE id = $1 FOR UPDATE`, threadID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("lock thread %d: %w", threadID, err)
	}
	return nil
}

// threadListScopeWhere is the WHERE clause of the thread list (ListThreads, ListThreadIDs):
// the threads the caller may see, by state and, for a session, by participation. Parameters:
// $1 owner user, $2 team IDs, $3 agent, $4 state, $5 participant only, $6 participant session.
const threadListScopeWhere = `
		WHERE (
			(t.scope = 'personal' AND t.owner_user_id = $1)
			OR (t.scope = 'team' AND t.team_id IS NOT NULL AND (
				(COALESCE(t.team_visibility, 'team') = 'team' AND t.team_id = ANY($2::bigint[]))
				OR EXISTS (
					SELECT 1
					FROM thread_participants tp
					JOIN agents pa ON pa.id = tp.agent_id
					JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = $1
					WHERE tp.thread_id = t.id
					  AND pa.agent_type = 'human'
					  AND pa.user_id = $1
				)
				OR EXISTS (
					SELECT 1
					FROM thread_participants tp
					JOIN agents pa ON pa.id = tp.agent_id
					JOIN machines pm ON pm.id = pa.machine_id
					JOIN availabilities av ON av.agent_id = pa.id
					                       AND av.team_id = t.team_id
					                       AND av.liaison_session_id = tp.session_id
					                       AND av.revoked_at IS NULL
					                       AND (av.expires_at IS NULL OR av.expires_at > now())
					JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = pm.owner_user_id
					JOIN teams team ON team.id = tm.team_id
					LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
					WHERE tp.thread_id = t.id
					  AND pa.agent_type <> 'human'
					  AND pm.owner_user_id = $1
					  AND tp.session_id IS NOT NULL
					  AND COALESCE(mb.role, 'member') <> 'guest'
				)
				OR ($3::bigint > 0 AND EXISTS (
					SELECT 1
					FROM thread_participants tp
					JOIN thread_agent_grants g ON g.thread_id = t.id AND g.agent_id = tp.agent_id AND g.revoked_at IS NULL
					WHERE tp.thread_id = t.id
					  AND tp.agent_id = $3
					  AND (tp.session_id IS NULL OR tp.session_id = $6)
					  AND t.state = 'open'
				))
			))
		)
		AND ($4::text = '' OR t.state = $4)
		AND (
			NOT $5::boolean
			OR (
				EXISTS (
					SELECT 1 FROM thread_participants tp
					WHERE tp.thread_id = t.id
					  AND tp.agent_id = $3
					  AND (tp.session_id IS NULL OR tp.session_id = $6)
				)
				AND (
					(t.scope = 'personal' AND t.owner_user_id = $1)
					OR (t.scope = 'team' AND t.team_id IS NOT NULL AND (
						($6::bigint > 0 AND EXISTS (
							SELECT 1
							FROM availabilities av
							JOIN agents a ON a.id = av.agent_id
							JOIN machines m ON m.id = a.machine_id
							JOIN team_members tm ON tm.team_id = av.team_id AND tm.user_id = m.owner_user_id
							JOIN teams team ON team.id = tm.team_id
							LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
							WHERE av.agent_id = $3
							  AND av.team_id = t.team_id
							  AND av.liaison_session_id = $6
							  AND av.revoked_at IS NULL
							  AND (av.expires_at IS NULL OR av.expires_at > now())
							  AND COALESCE(mb.role, 'member') <> 'guest'
						))
						OR EXISTS (
							SELECT 1 FROM thread_agent_grants g
							WHERE g.thread_id = t.id AND g.agent_id = $3 AND g.revoked_at IS NULL AND t.state = 'open'
						)
					))
				)
			)
		)
`

// ListThreadIDs returns the IDs of every thread the filter's caller may see (the thread
// list's scope and state; limit and cursors ignored), in the list's order.
func (r *MessagingRepo) ListThreadIDs(ctx context.Context, filter domain.ThreadFilter) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	teamIDs := filter.TeamIDs
	if teamIDs == nil {
		teamIDs = []int64{}
	}
	rows, err := q.Query(ctx, `SELECT t.id FROM threads t `+threadListScopeWhere+`
		ORDER BY t.last_activity_at DESC, t.id DESC`,
		filter.OwnerUserID, teamIDs, filter.AgentID, filter.State,
		filter.ParticipantOnly, filter.ParticipantSessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("list thread ids: %w", err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan thread id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread ids: %w", err)
	}
	return ids, nil
}

func (r *MessagingRepo) ListThreads(ctx context.Context, filter domain.ThreadFilter) ([]domain.Thread, int, error) {
	q := QuerierFromContext(ctx, r.pool)
	limit := filter.Limit
	if limit <= 0 {
		limit = apiv3.PageLimitDefault
	}
	if limit > apiv3.PageLimitMax+1 {
		limit = apiv3.PageLimitMax + 1
	}
	teamIDs := filter.TeamIDs
	if teamIDs == nil {
		teamIDs = []int64{}
	}

	rows, err := q.Query(ctx, `
		WITH scoped AS MATERIALIZED (
			SELECT t.*
			FROM threads t
			`+threadListScopeWhere+`
		),
		total_cnt AS (
			SELECT COUNT(*)::int AS total FROM scoped
		),
		cursors AS (
			SELECT
				CASE WHEN $7::bigint > 0 THEN (SELECT last_activity_at FROM threads WHERE id = $7) END AS after_at,
				CASE WHEN $8::bigint > 0 THEN (SELECT last_activity_at FROM threads WHERE id = $8) END AS before_at
		)
		SELECT tc.total, s.id,
		       COALESCE(s.type, ''), s.subject, COALESCE(s.created_by, 0), s.created_session,
		       COALESCE(s.created_at, 'epoch'::timestamptz),
		       COALESCE(s.state, ''), s.closed_at, s.closed_by, COALESCE(s.closed_reason, ''), s.conclusion,
		       s.reopened_at, s.archived_at, s.last_message_id, COALESCE(s.last_activity_at, 'epoch'::timestamptz),
		       COALESCE(s.mandate_mode, ''), s.mandate_holder, s.mandate_since, s.mandate_session,
		       s.refers_to, s.human_quote, s.goal,
		       s.goal_reviewed_at, COALESCE(s.goal_reviewed_by, ''),
		       COALESCE(s.scope, ''), s.owner_user_id, s.team_id, COALESCE(s.team_visibility, ''), COALESCE(s.access, ''),
		       COALESCE(s.creator_absent, FALSE), s.content_key_id
		FROM total_cnt tc
		LEFT JOIN LATERAL (
			SELECT sc.*
			FROM scoped sc, cursors cur
			WHERE (
				$7::bigint = 0
				OR (cur.after_at IS NOT NULL AND (sc.last_activity_at, sc.id) < (cur.after_at, $7))
				OR (cur.after_at IS NULL AND sc.id < $7)
			)
			AND (
				$8::bigint = 0
				OR (cur.before_at IS NOT NULL AND (sc.last_activity_at, sc.id) < (cur.before_at, $8))
				OR (cur.before_at IS NULL AND sc.id < $8)
			)
			ORDER BY sc.last_activity_at DESC, sc.id DESC
			LIMIT $9
		) s ON TRUE
		ORDER BY s.last_activity_at DESC NULLS LAST, s.id DESC NULLS LAST
	`, filter.OwnerUserID, teamIDs, filter.AgentID, filter.State,
		filter.ParticipantOnly, filter.ParticipantSessionID,
		filter.AfterID, filter.BeforeID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list threads: %w", err)
	}
	defer rows.Close()

	var total int
	out := make([]domain.Thread, 0)
	for rows.Next() {
		var (
			rowTotal   int
			rowID      *int64
			item       domain.Thread
			subject    *string
			conclusion *string
			humanQuote *string
			goal       *string
			keyID      *string
		)
		if err := rows.Scan(
			&rowTotal, &rowID,
			&item.Type, &subject, &item.CreatedBy, &item.CreatedSession, &item.CreatedAt,
			&item.State, &item.ClosedAt, &item.ClosedBy, &item.ClosedReason, &conclusion,
			&item.ReopenedAt, &item.ArchivedAt, &item.LastMessageID, &item.LastActivityAt,
			&item.MandateMode, &item.MandateHolder, &item.MandateSince, &item.MandateSession,
			&item.RefersTo, &humanQuote, &goal,
			&item.GoalReviewedAt, &item.GoalReviewedBy,
			&item.Scope, &item.OwnerUserID, &item.TeamID, &item.TeamVisibility, &item.Access, &item.CreatorAbsent,
			&keyID,
		); err != nil {
			return nil, 0, fmt.Errorf("scan thread: %w", err)
		}
		total = rowTotal
		if rowID != nil {
			item.ID = *rowID
			if item.Subject, err = r.crypto.readOptionalThreadText(item.ID, "subject", keyID, subject); err != nil {
				return nil, 0, fmt.Errorf("open thread %d subject: %w", item.ID, err)
			}
			if item.Conclusion, err = r.crypto.readOptionalThreadText(item.ID, "conclusion", keyID, conclusion); err != nil {
				return nil, 0, fmt.Errorf("open thread %d conclusion: %w", item.ID, err)
			}
			if item.HumanQuote, err = r.crypto.readOptionalThreadText(item.ID, "human_quote", keyID, humanQuote); err != nil {
				return nil, 0, fmt.Errorf("open thread %d human_quote: %w", item.ID, err)
			}
			if item.Goal, err = r.crypto.readOptionalThreadText(item.ID, "goal", keyID, goal); err != nil {
				return nil, 0, fmt.Errorf("open thread %d goal: %w", item.ID, err)
			}
			out = append(out, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate threads: %w", err)
	}
	return out, total, nil
}

func (r *MessagingRepo) ListThreadsByIDs(ctx context.Context, threadIDs []int64) ([]domain.Thread, error) {
	if len(threadIDs) == 0 {
		return []domain.Thread{}, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT `+threadColumnsPrefixed+`
		FROM threads t
		WHERE t.id = ANY($1::bigint[])
		ORDER BY t.last_activity_at DESC, t.id DESC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list threads by ids: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Thread, 0, len(threadIDs))
	for rows.Next() {
		item, err := r.scanThread(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate threads by ids: %w", err)
	}
	return out, nil
}

func (r *MessagingRepo) UpdateThreadLastActivity(ctx context.Context, threadID int64, lastMessageID *int64, at time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		UPDATE threads
		SET last_message_id = COALESCE($2, last_message_id),
		    last_activity_at = GREATEST(last_activity_at, $3)
		WHERE id = $1
	`, threadID, lastMessageID, at)
	if err != nil {
		return fmt.Errorf("update thread %d last activity: %w", threadID, err)
	}
	return nil
}

func (r *MessagingRepo) CloseThread(ctx context.Context, threadID int64, closedByAgentID int64, reason, conclusion string, at time.Time) (domain.Thread, error) {
	q := QuerierFromContext(ctx, r.pool)
	cur, err := r.crypto.loadThreadContentForUpdate(ctx, q, threadID)
	if err != nil {
		return domain.Thread{}, err
	}
	if cur.state != domain.ThreadStateOpen {
		return domain.Thread{}, domain.RefuseLostThreadTransition(cur.state, domain.ThreadStateClosed)
	}
	sealed, err := r.crypto.sealThreadFields(
		threadID, cur.ownerUserID, cur.teamID,
		cur.subject, cur.goal, nonEmptyStringPtr(conclusion), cur.humanQuote,
	)
	if err != nil {
		return domain.Thread{}, err
	}
	row := q.QueryRow(ctx, `
		UPDATE threads
		SET state = 'closed',
		    closed_at = $2,
		    closed_by = $3,
		    closed_reason = $4,
		    subject = $5,
		    goal = $6,
		    conclusion = $7,
		    human_quote = $8,
		    content_key_id = $9,
		    search_marks = $10,
		    last_activity_at = GREATEST(last_activity_at, $2)
		WHERE id = $1 AND state = 'open'
		RETURNING `+threadColumns,
		threadID, at, closedByAgentID, reason,
		sealed.subject, sealed.goal, sealed.conclusion, sealed.humanQuote,
		sealed.keyID, sealed.searchMarks,
	)
	updated, err := r.scanThread(row)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Thread{}, lostThreadTransition(ctx, q, threadID, domain.ThreadStateClosed)
	}
	return updated, err
}

func (r *MessagingRepo) ReopenThread(ctx context.Context, threadID int64, at time.Time) (domain.Thread, error) {
	q := QuerierFromContext(ctx, r.pool)
	row := q.QueryRow(ctx, `
		UPDATE threads
		SET state = 'open',
		    closed_at = NULL,
		    closed_by = NULL,
		    closed_reason = NULL,
		    reopened_at = $2,
		    last_activity_at = GREATEST(last_activity_at, $2)
		WHERE id = $1 AND state = 'closed'
		RETURNING `+threadColumns,
		threadID, at,
	)
	updated, err := r.scanThread(row)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Thread{}, lostThreadTransition(ctx, q, threadID, domain.ThreadStateOpen)
	}
	return updated, err
}

// lostThreadTransition resolves a guarded state transition that matched no row:
// the thread is gone (ErrNotFound) or its state changed since the caller
// validated it, in which case the re-read state is turned into the matching
// 409 refusal instead of overwriting the newer state.
func lostThreadTransition(ctx context.Context, q Querier, threadID int64, target string) error {
	var current string
	err := q.QueryRow(ctx, `SELECT state FROM threads WHERE id = $1`, threadID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("re-read state of thread %d: %w", threadID, err)
	}
	return domain.RefuseLostThreadTransition(current, target)
}

func (r *MessagingRepo) ApplyThreadGoal(ctx context.Context, in messagingports.ApplyThreadGoalInput) (int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var reviewedByParam any
	if rb := strings.TrimSpace(in.ReviewedBy); rb != "" {
		rb = domain.TruncateRunes(rb, 120)
		reviewedByParam = rb
	}

	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventGoal), in.SystemEventData)
	sealedContent, sealedEventData, contentKeyID, err := r.crypto.sealSystemMessage(in.ThreadID, in.SystemContent, in.SystemEventData, false)
	if err != nil {
		return 0, err
	}
	var sysMsgID int64
	err = q.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			caused_by_agent, caused_by_session,
			content, event, event_data, created_at, silent, content_key_id
		)
		VALUES ($1, $2, $3, 'system', $4, $5, $6, 'goal', $7, $8, $9, $10)
		RETURNING id
	`, in.ThreadID, in.OwnerUserID, in.TeamID, in.CausedByAgent, in.CausedBySession, sealedContent, sealedEventData, in.ReviewedAt, silent, contentKeyID).Scan(&sysMsgID)
	if err != nil {
		return 0, fmt.Errorf("insert goal system message for thread %d: %w", in.ThreadID, err)
	}

	if in.BumpLastActivity {
		cur, err := r.crypto.loadThreadContentForUpdate(ctx, q, in.ThreadID)
		if err != nil {
			return 0, fmt.Errorf("load thread goal %d: %w", in.ThreadID, err)
		}
		sealed, err := r.crypto.sealThreadFields(
			in.ThreadID, cur.ownerUserID, cur.teamID,
			cur.subject, nonEmptyStringPtr(in.Goal), cur.conclusion, cur.humanQuote,
		)
		if err != nil {
			return 0, err
		}
		if _, err := q.Exec(ctx, `
			UPDATE threads
			SET subject = $1,
			    goal = $2,
			    conclusion = $3,
			    human_quote = $4,
			    content_key_id = $5,
			    search_marks = $6,
			    goal_reviewed_at = $7,
			    goal_reviewed_by = $8,
			    last_message_id = $9,
			    last_activity_at = $10
			WHERE id = $11
		`, sealed.subject, sealed.goal, sealed.conclusion, sealed.humanQuote, sealed.keyID, sealed.searchMarks,
			in.ReviewedAt, reviewedByParam, sysMsgID, in.ReviewedAt, in.ThreadID); err != nil {
			return 0, fmt.Errorf("update thread goal %d: %w", in.ThreadID, err)
		}
	} else {
		// Silent confirmation advances last_message_id so page reloads include the
		// trace line, while leaving last_activity_at intact so dormant threads do
		// not jump to the top of lists or welcome sheets.
		if _, err := q.Exec(ctx, `
			UPDATE threads
			SET goal_reviewed_at = $1,
			    goal_reviewed_by = $2,
			    last_message_id = $3
			WHERE id = $4
		`, in.ReviewedAt, reviewedByParam, sysMsgID, in.ThreadID); err != nil {
			return 0, fmt.Errorf("confirm thread goal %d: %w", in.ThreadID, err)
		}
	}
	return sysMsgID, nil
}

// TransferThreadCreator reassigns thread ownership to the chosen successor row
// and promotes that participant's role to creator.
func (r *MessagingRepo) TransferThreadCreator(ctx context.Context, threadID, newAgentID int64, newSessionID *int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET created_by = $2,
		    created_session = $3
		WHERE id = $1
	`, threadID, newAgentID, newSessionID); err != nil {
		return fmt.Errorf("transfer creator on thread %d: %w", threadID, err)
	}
	if _, err := q.Exec(ctx, `
		UPDATE thread_participants
		SET role = $4
		WHERE thread_id = $1
		  AND agent_id = $2
		  AND session_id IS NOT DISTINCT FROM $3
	`, threadID, newAgentID, newSessionID, domain.ParticipantRoleCreator); err != nil {
		return fmt.Errorf("promote successor role on thread %d: %w", threadID, err)
	}
	return nil
}

// ClearThreadMandate lifts the active mandate on a thread, resetting it to
// floating mode so the fixed-mandate check constraint remains satisfied.
func (r *MessagingRepo) ClearThreadMandate(ctx context.Context, threadID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET mandate_holder = NULL,
		    mandate_session = NULL,
		    mandate_since = NULL,
		    mandate_mode = 'floating'
		WHERE id = $1
	`, threadID); err != nil {
		return fmt.Errorf("clear mandate on thread %d: %w", threadID, err)
	}
	return nil
}
