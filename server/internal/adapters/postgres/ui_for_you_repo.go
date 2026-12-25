package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (r *UIRepo) GetForYou(ctx context.Context, userID int64, platformAdmin bool, now time.Time) (uiports.UIForYouData, error) {
	return r.getForYou(ctx, userID, platformAdmin, now, true)
}

func (r *UIRepo) GetForYouWithoutAlerts(ctx context.Context, userID int64, platformAdmin bool, now time.Time) (uiports.UIForYouData, error) {
	return r.getForYou(ctx, userID, platformAdmin, now, false)
}

// ListForYouProjectAlerts loads only the open project alerts, for the fallback
// used when ProjectsService cannot supply them.
func (r *UIRepo) ListForYouProjectAlerts(ctx context.Context, userID int64) ([]uiports.UIProjectAlert, error) {
	return r.loadForYouProjectAlerts(ctx, userID)
}

func (r *UIRepo) getForYou(ctx context.Context, userID int64, platformAdmin bool, now time.Time, includeAlerts bool) (uiports.UIForYouData, error) {
	out := uiports.UIForYouData{
		PendingRequests:    make([]uiports.UIPendingRequest, 0),
		PendingEnrollments: make([]domain.Enrollment, 0),
		ProjectAlerts:      make([]uiports.UIProjectAlert, 0),
		UnseenHandoffs:     make([]uiports.UIUnseenHandoff, 0),
		Drifts:             make([]uiports.UIProjectDrift, 0),
	}

	// The newcomer guide stays until an agent has replied to the user.
	guide, err := r.loadNewcomerGuide(ctx, userID)
	if err != nil {
		return uiports.UIForYouData{}, err
	}
	out.Guide = guide

	// 1. Open requests targeting the user's human agents in visible open threads.
	items, foreignReqs, foreignAgentIDs, err := r.loadForYouPendingRequests(ctx, userID)
	if err != nil {
		return uiports.UIForYouData{}, err
	}
	out.PendingRequests = items
	r.applyForYouPublicRequestNames(ctx, out.PendingRequests, foreignReqs, foreignAgentIDs, userID, now)
	visible := out.PendingRequests[:0]
	for _, q := range out.PendingRequests {
		if domain.ReminderRankAt(q.RemindAt, now) != domain.ReminderRankHidden {
			visible = append(visible, q)
		}
	}
	out.PendingRequests = visible

	// 2. Pending machine enrollments (platform administrators only).
	if platformAdmin {
		enrollments, err := r.loadForYouPendingEnrollments(ctx, now)
		if err != nil {
			return uiports.UIForYouData{}, err
		}
		out.PendingEnrollments = enrollments
	}

	// 3. Unresolved project alerts for the user (skipped when ProjectsService loads them).
	if includeAlerts {
		alerts, err := r.loadForYouProjectAlerts(ctx, userID)
		if err != nil {
			return uiports.UIForYouData{}, err
		}
		out.ProjectAlerts = alerts
	}

	// 4. Unseen abandoned handoffs and silent completed handoffs for the user.
	handoffs, err := r.loadForYouUnseenHandoffs(ctx, userID, now)
	if err != nil {
		return uiports.UIForYouData{}, err
	}
	out.UnseenHandoffs = handoffs

	// 5. Unresolved project drifts for direct GetForYou callers.
	if includeAlerts {
		drifts, err := r.loadForYouProjectDrifts(ctx, userID)
		if err != nil {
			return uiports.UIForYouData{}, err
		}
		out.Drifts = drifts
	}

	return out, nil
}

type forYouPendingReqMeta struct {
	idx       int
	agentID   int64
	teamID    *int64
	agentType string
	ownerName string
}

// forYouQuestionColumnsSQL and forYouQuestionJoinsSQL read a question as For
// You shows it to the person $1; scanForYouQuestion reads the columns.
const forYouQuestionColumnsSQL = `
		       m.id, m.thread_id, t.subject, t.team_id,
		       COALESCE(aa.id, 0), COALESCE(aa.agent_type, ''),
		       COALESCE(aa.user_id, am.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, ''),
		       (gw.id IS NOT NULL) AS is_guest,
		       CASE
		         WHEN aa.id IS NULL THEN ''
		         WHEN gw.id IS NOT NULL THEN gw.name
		         WHEN aa.agent_type = 'human' THEN aa.name || '@odea'
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN COALESCE(aa.name || '@' || am.name, aa.name)
		         ELSE aa.name
		       END,
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN s.code
		         ELSE NULL
		       END,
		       s.role,
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN NULLIF(aa.repo, '')
		         ELSE NULL
		       END,
		       COALESCE(NULLIF(BTRIM(m.content), ''), NULLIF(BTRIM(m.summary), ''), ''),
		       m.summary, m.options, m.recommended, m.created_at,
		       rs.received_at, rs.started_at, rs.eta_minutes, qr.remind_at, m.confidences, m.stakes,
		       ps.display_name, rc.slot, rc.color`

const forYouQuestionJoinsSQL = `
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		JOIN request_statuses rs ON rs.message_id = m.id
		JOIN agents ta ON ta.id = rs.agent_id
		LEFT JOIN question_reminders qr ON qr.message_id = m.id AND qr.user_id = $1
		LEFT JOIN agents aa ON aa.id = m.author_agent
		LEFT JOIN machines am ON am.id = aa.machine_id
		LEFT JOIN users au ON au.id = COALESCE(aa.user_id, am.owner_user_id)
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN gateways gw ON gw.agent_id = m.author_agent AND gw.thread_id = m.thread_id
		LEFT JOIN repositories pj ON pj.id = m.project_id AND pj.owner_user_id = $1
		LEFT JOIN repositories ps ON ps.id = COALESCE(pj.merged_into_id, pj.id)
		LEFT JOIN repo_colors rc ON rc.owner_user_id = $1 AND rc.repo = aa.repo
		  AND (am.owner_user_id = $1 OR am.owner_user_id IS NULL)
		  AND aa.repo NOT IN ('', 'aucun')
`

func (r *UIRepo) loadForYouPendingRequests(ctx context.Context, userID int64) ([]uiports.UIPendingRequest, []forYouPendingReqMeta, []int64, error) {
	items := make([]uiports.UIPendingRequest, 0)
	reqRows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT ON (m.id) `+forYouQuestionColumnsSQL+forYouQuestionJoinsSQL+`
		WHERE m.kind IN ('request', 'demande')
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND t.state IN ('open', 'ouvert')
		  AND rs.done_at IS NULL
		  AND ta.agent_type = 'human'
		  AND (ta.user_id = $1 OR (t.owner_user_id = $1 AND ta.user_id IS NULL))
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY m.id ASC, ta.id ASC
		LIMIT 100
	`, userID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("query pending requests: %w", err)
	}
	defer reqRows.Close()

	var foreignReqs []forYouPendingReqMeta
	var foreignAgentIDs []int64
	for reqRows.Next() {
		item, foreign, err := scanForYouQuestion(reqRows, userID)
		if err != nil {
			return nil, nil, nil, err
		}
		if foreign != nil {
			foreign.idx = len(items)
			foreignReqs = append(foreignReqs, *foreign)
			foreignAgentIDs = append(foreignAgentIDs, foreign.agentID)
		}
		items = append(items, item)
	}
	if err := reqRows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("iterate pending requests: %w", err)
	}

	return items, foreignReqs, foreignAgentIDs, nil
}

// scanForYouQuestion reads forYouQuestionColumnsSQL, then the columns of extra.
// The meta is set when the author is another person's agent, whose name the
// caller replaces with the public one.
func scanForYouQuestion(row pgx.Rows, userID int64, extra ...any) (uiports.UIPendingRequest, *forYouPendingReqMeta, error) {
	var (
		item        uiports.UIPendingRequest
		summary     *string
		teamID      *int64
		authorID    int64
		authorType  string
		authorOwner int64
		ownerName   string
		isGuest     bool
		confidences []byte
		stakes      *string
		projectName *string
		colorHex    *string
	)
	dest := []any{
		&item.MessageID, &item.ThreadID, &item.ThreadSubject, &teamID,
		&authorID, &authorType, &authorOwner, &ownerName, &isGuest,
		&item.AuthorHandle, &item.AuthorSessionCode, &item.AuthorSessionRole, &item.AuthorRepo,
		&item.Content, &summary, &item.Options,
		&item.Recommended, &item.CreatedAt,
		&item.ReceivedAt, &item.StartedAt, &item.ETAMinutes, &item.RemindAt,
		&confidences, &stakes, &projectName, &item.ColorSlot, &colorHex,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return item, nil, fmt.Errorf("scan pending request: %w", err)
	}
	confs, err := decodeCardInts(confidences)
	if err != nil {
		return item, nil, fmt.Errorf("decode confidences of request %d: %w", item.MessageID, err)
	}
	item.Confidences = confs
	item.Stakes = derefText(stakes)
	item.ProjectName = derefText(projectName)
	item.ColorHex = derefText(colorHex)
	item.Summary = derefText(summary)
	item.AuthorAgentType = authorType
	if authorID > 0 && authorOwner > 0 && authorOwner != userID && !isGuest && !domain.IsHumanAgentType(authorType) && !domain.IsGuestAgentType(authorType) {
		return item, &forYouPendingReqMeta{agentID: authorID, teamID: teamID, agentType: authorType, ownerName: ownerName}, nil
	}
	return item, nil, nil
}

// decodeCardInts reads a JSON array of integers of a card, such as its
// confidences or its answer options; nil when the column is NULL.
func decodeCardInts(raw []byte) ([]int, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out []int
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *UIRepo) applyForYouPublicRequestNames(ctx context.Context, items []uiports.UIPendingRequest, foreignReqs []forYouPendingReqMeta, foreignAgentIDs []int64, userID int64, now time.Time) {
	if len(foreignReqs) > 0 {
		pubNames := resolvePublicAgentNames(ctx, r.q(ctx), foreignAgentIDs, nil)
		var teamIDs []int64
		for _, fm := range foreignReqs {
			if fm.teamID != nil && *fm.teamID > 0 {
				teamIDs = append(teamIDs, *fm.teamID)
			}
		}
		availByTeam := lookupAgentAvailabilityRefsByTeams(ctx, r.q(ctx), teamIDs, foreignAgentIDs, now)
		for _, fm := range foreignReqs {
			pn, ok := pubNames[fm.agentID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: fm.ownerName,
					AgentType:        fm.agentType,
				})
			}
			ref := domain.FormatPublicAgentRef(fm.agentID)
			if fm.teamID != nil && *fm.teamID > 0 {
				if rStr := availByTeam[*fm.teamID][fm.agentID]; rStr != "" {
					ref = rStr
				}
			}
			it := &items[fm.idx]
			it.AuthorHandle = pn.Name
			it.AuthorExternal = true
			it.AuthorPublicNameSource = pn.Source
			it.AuthorOwnerName = pn.Owner
			it.AuthorRef = ref
		}
	}
}

func (r *UIRepo) loadForYouPendingEnrollments(ctx context.Context, now time.Time) ([]domain.Enrollment, error) {
	enrollments := make([]domain.Enrollment, 0)
	enrRows, err := r.q(ctx).Query(ctx, `
		SELECT id, owner_user_id, device_code_hash, user_code, machine_name,
		       account, kind, state, requested_at, expires_at, requested_ip,
		       interval_seconds, last_poll_at, polls_count, decided_at,
		       decided_by, decision_note, replace_active, delivered_at
		FROM enrollments
		WHERE state = 'pending' AND expires_at > $1
		ORDER BY requested_at DESC
		LIMIT 50
	`, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("query pending enrollments: %w", err)
	}
	defer enrRows.Close()

	for enrRows.Next() {
		var (
			e                                             domain.Enrollment
			account, requestedIP, decidedBy, decisionNote *string
		)
		if err := enrRows.Scan(
			&e.ID, &e.OwnerUserID, &e.DeviceCodeHash, &e.UserCode, &e.MachineName,
			&account, &e.Kind, &e.State, &e.RequestedAt, &e.ExpiresAt, &requestedIP,
			&e.IntervalSeconds, &e.LastPollAt, &e.PollsCount, &e.DecidedAt,
			&decidedBy, &decisionNote, &e.ReplaceActive, &e.DeliveredAt,
		); err != nil {
			return nil, fmt.Errorf("scan pending enrollment: %w", err)
		}
		e.Account = derefText(account)
		e.RequestedIP = derefText(requestedIP)
		e.DecidedBy = derefText(decidedBy)
		e.DecisionNote = derefText(decisionNote)
		enrollments = append(enrollments, e)
	}
	if err := enrRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending enrollments: %w", err)
	}

	return enrollments, nil
}

func (r *UIRepo) loadForYouProjectAlerts(ctx context.Context, userID int64) ([]uiports.UIProjectAlert, error) {
	alerts := make([]uiports.UIProjectAlert, 0)
	alertRows, err := r.q(ctx).Query(ctx, `
		SELECT a.id, a.repository_id, r.canonical_key, r.display_name,
		       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC),
		       r.all_spaces,
		       a.kind, a.base_version, a.new_version, a.actor_label, a.reason, a.created_at
		FROM repository_alerts a
		JOIN repositories r ON r.id = a.repository_id
		WHERE a.owner_user_id = $1 AND a.resolved_at IS NULL
		ORDER BY a.created_at DESC
		LIMIT 100
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query project alerts: %w", err)
	}
	defer alertRows.Close()

	for alertRows.Next() {
		var item uiports.UIProjectAlert
		if err := alertRows.Scan(
			&item.ID, &item.RepositoryID, &item.RepositoryKey, &item.RepositoryName, &item.Spaces, &item.AllSpaces,
			&item.Kind, &item.BaseVersion, &item.NewVersion, &item.ActorLabel,
			&item.Reason, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan project alert: %w", err)
		}
		alerts = append(alerts, item)
	}
	if err := alertRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project alerts: %w", err)
	}

	return alerts, nil
}

const (
	forYouUnseenHandoffsMax       = 50
	forYouUnseenHandoffsScanLimit = 200
)

const forYouUnseenHandoffsQuery = `
		SELECT h.id, h.session_id, s.code, h.state, h.trigger_kind,
		       h.reason, h.requested_at, h.abandoned_at, h.done_at, h.seen_at,
		       (s.ended_at IS NOT NULL) AS session_ended,
		       CASE
		           WHEN h.state = 'abandoned' AND s.ended_at IS NULL THEN EXISTS (
		               SELECT 1 FROM handoffs h2
		               WHERE h2.session_id = h.session_id
		                 AND h2.state = 'done'
		                 AND h2.id > h.id
		           )
		           ELSE FALSE
		       END AS later_handoff_succeeded,
		       h.successor_session_id,
		       (succ.id IS NOT NULL AND succ.ended_at IS NOT NULL) AS successor_ended,
		       CASE
		           WHEN h.state = 'done' AND h.successor_session_id IS NOT NULL AND h.done_at IS NOT NULL AND succ.ended_at IS NULL THEN (
		               EXISTS (
		                   SELECT 1 FROM messages m
		                   WHERE m.author_session = h.successor_session_id
		                     AND m.kind IN ('message', 'request')
		                     AND m.deleted_at IS NULL
		                     AND m.created_at >= h.done_at
		               )
		               OR EXISTS (
		                   SELECT 1 FROM reactions r
		                   WHERE r.session_id = h.successor_session_id
		                     AND r.created_at >= h.done_at
		               )
		               OR EXISTS (
		                   SELECT 1 FROM activity_minutes am
		                   WHERE am.session_id = h.successor_session_id
		                     AND am.minute >= date_trunc('minute', h.done_at)
		                     AND (
		                         am.working_seconds > 0
		                         OR am.requests > 0
		                         OR am.input_tokens > 0
		                         OR am.output_tokens > 0
		                         OR am.cache_write_tokens > 0
		                     )
		               )
		           )
		           ELSE FALSE
		       END AS successor_worked
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		LEFT JOIN sessions succ ON succ.id = h.successor_session_id
		WHERE h.owner_user_id = $1
		  AND h.seen_at IS NULL
		  AND (
		      (h.state = 'abandoned' AND s.ended_at IS NULL)
		      OR (
		          h.state = 'done'
		          AND h.done_at IS NOT NULL
		          AND h.done_at < $2
		          AND h.successor_session_id IS NOT NULL
		          AND succ.ended_at IS NULL
		          AND NOT EXISTS (
		              SELECT 1 FROM messages m
		              WHERE m.author_session = h.successor_session_id
		                AND m.kind IN ('message', 'request')
		                AND m.deleted_at IS NULL
		                AND m.created_at >= h.done_at
		          )
		      )
		  )
		ORDER BY h.requested_at DESC
		LIMIT $3
`

func (r *UIRepo) loadForYouUnseenHandoffs(ctx context.Context, userID int64, now time.Time) ([]uiports.UIUnseenHandoff, error) {
	silentCutoff := now.UTC().Add(-time.Duration(domain.HandoffDefaultReturnDelayMins * float64(time.Minute)))
	handoffs := make([]uiports.UIUnseenHandoff, 0)
	handoffRows, err := r.q(ctx).Query(ctx, forYouUnseenHandoffsQuery, userID, silentCutoff, forYouUnseenHandoffsScanLimit)
	if err != nil {
		return nil, fmt.Errorf("query unseen handoffs: %w", err)
	}
	defer handoffRows.Close()

	for handoffRows.Next() {
		var (
			item   uiports.UIUnseenHandoff
			reason *string
		)
		if err := handoffRows.Scan(
			&item.ID, &item.SessionID, &item.SessionCode, &item.State,
			&item.TriggerKind, &reason, &item.RequestedAt, &item.AbandonedAt, &item.DoneAt, &item.SeenAt,
			&item.SessionEnded, &item.LaterHandoffSucceeded,
			&item.SuccessorSessionID, &item.SuccessorEnded, &item.SuccessorWorked,
		); err != nil {
			return nil, fmt.Errorf("scan unseen handoff: %w", err)
		}
		item.Reason = derefText(reason)
		dec := domain.EvaluateForYouHandoffCard(domain.ForYouHandoffFacts{
			State:                 item.State,
			Seen:                  item.SeenAt != nil,
			AbandonedAt:           item.AbandonedAt,
			DoneAt:                item.DoneAt,
			SessionEnded:          item.SessionEnded,
			LaterHandoffSucceeded: item.LaterHandoffSucceeded,
			HasSuccessor:          item.SuccessorSessionID != nil,
			SuccessorEnded:        item.SuccessorEnded,
			SuccessorWorked:       item.SuccessorWorked,
		}, now)
		if !dec.Show {
			continue
		}
		item.Silent = dec.Silent
		handoffs = append(handoffs, item)
		if len(handoffs) >= forYouUnseenHandoffsMax {
			break
		}
	}
	if err := handoffRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate unseen handoffs: %w", err)
	}

	return handoffs, nil
}

func (r *UIRepo) loadForYouProjectDrifts(ctx context.Context, userID int64) ([]uiports.UIProjectDrift, error) {
	drifts := make([]uiports.UIProjectDrift, 0)
	driftRows, err := r.q(ctx).Query(ctx, `
		SELECT d.id, d.repository_id, r.canonical_key, r.display_name,
		       ARRAY(SELECT s.key FROM repository_spaces rs JOIN spaces s ON s.id = rs.space_id WHERE rs.repository_id = r.id ORDER BY s.key ASC),
		       r.all_spaces,
		       d.machine_id, m.name, d.kind, d.subject, d.summary, d.detected_at
		FROM repository_drifts d
		JOIN repositories r ON r.id = d.repository_id
		JOIN machines m ON m.id = d.machine_id
		WHERE d.owner_user_id = $1 AND d.resolved_at IS NULL
		ORDER BY d.detected_at DESC
		LIMIT 100
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query project drifts: %w", err)
	}
	defer driftRows.Close()

	for driftRows.Next() {
		var item uiports.UIProjectDrift
		if err := driftRows.Scan(
			&item.ID, &item.RepositoryID, &item.RepositoryKey, &item.RepositoryName, &item.Spaces, &item.AllSpaces,
			&item.MachineID, &item.MachineName, &item.Kind, &item.Subject,
			&item.Summary, &item.DetectedAt,
		); err != nil {
			return nil, fmt.Errorf("scan project drift: %w", err)
		}
		drifts = append(drifts, item)
	}
	if err := driftRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project drifts: %w", err)
	}

	return drifts, nil
}
