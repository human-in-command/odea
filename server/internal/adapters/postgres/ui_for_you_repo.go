package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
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

	silentCutoff := now.UTC().Add(-time.Duration(domain.HandoffDefaultReturnDelayMins * float64(time.Minute)))
	rows, err := r.q(ctx).Query(ctx, forYouMainQuery(), userID, silentCutoff, forYouUnseenHandoffsScanLimit, platformAdmin, includeAlerts, now.UTC())
	if err != nil {
		return uiports.UIForYouData{}, fmt.Errorf("query for you: %w", err)
	}
	defer rows.Close()

	state := forYouMainScanState{
		out:             &out,
		answeredAtByMsg: make(map[int64]*time.Time),
		recipientsByMsg: make(map[int64][]domain.QuestionRecipientFact),
	}
	var agentReplied bool
	for rows.Next() {
		replied, err := r.appendForYouMainRow(rows, userID, now, &state)
		if err != nil {
			return uiports.UIForYouData{}, err
		}
		if replied {
			agentReplied = true
		}
	}
	if err := rows.Err(); err != nil {
		return uiports.UIForYouData{}, fmt.Errorf("iterate for you: %w", err)
	}
	rows.Close()

	// The newcomer guide stays until an agent has replied to the user.
	if !agentReplied {
		guide, err := r.loadNewcomerGuide(ctx, userID)
		if err != nil {
			return uiports.UIForYouData{}, err
		}
		out.Guide = guide
	}

	r.applyForYouPublicRequestNames(ctx, out.PendingRequests, state.foreignReqs, state.foreignAgentIDs, userID, now)
	applyForYouQuestionAnswerStates(out.PendingRequests, state.answeredAtByMsg, state.recipientsByMsg)
	visible := out.PendingRequests[:0]
	for _, req := range out.PendingRequests {
		if domain.ReminderRankAt(req.RemindAt, now) != domain.ReminderRankHidden {
			visible = append(visible, req)
		}
	}
	out.PendingRequests = visible
	return out, nil
}

type forYouMainScanState struct {
	out             *uiports.UIForYouData
	foreignReqs     []forYouPendingReqMeta
	foreignAgentIDs []int64
	answeredAtByMsg map[int64]*time.Time
	recipientsByMsg map[int64][]domain.QuestionRecipientFact
}

type forYouMainScanRow struct {
	section                    string
	ord, id1, id2, id3, id4    int64
	opt1                       *int64
	i1, i2, i3                 *int
	b1, b2, b3, b4             bool
	ts1, ts2, ts3, ts4, ts5    *time.Time
	s1, s2, s3, s4, s5, s6, s7 *string
	s8, s9, s10, s11, s12, s13 *string
	j1, j2                     []byte
	arr1                       []string
	tk1                        *string
}

func (r *UIRepo) appendForYouMainRow(
	rows pgx.Rows,
	userID int64,
	now time.Time,
	state *forYouMainScanState,
) (bool, error) {
	var row forYouMainScanRow
	if err := rows.Scan(
		&row.section, &row.ord, &row.id1, &row.id2, &row.id3, &row.id4, &row.opt1,
		&row.i1, &row.i2, &row.i3, &row.b1, &row.b2, &row.b3, &row.b4,
		&row.ts1, &row.ts2, &row.ts3, &row.ts4, &row.ts5,
		&row.s1, &row.s2, &row.s3, &row.s4, &row.s5, &row.s6, &row.s7,
		&row.s8, &row.s9, &row.s10, &row.s11, &row.s12, &row.s13,
		&row.j1, &row.j2, &row.arr1, &row.tk1,
	); err != nil {
		return false, fmt.Errorf("scan for you row: %w", err)
	}
	out := state.out
	switch row.section {
	case "guide_replied":
		return row.b1, nil
	case "request":
		return false, r.appendForYouMainRequest(row, userID, state)
	case "request_recipient":
		appendForYouMainRequestRecipient(row, state.recipientsByMsg)
	case "enrollment":
		out.PendingEnrollments = append(out.PendingEnrollments, domain.Enrollment{
			ID:              row.id1,
			OwnerUserID:     row.opt1,
			DeviceCodeHash:  derefText(row.s1),
			UserCode:        derefText(row.s2),
			MachineName:     derefText(row.s3),
			Account:         derefText(row.s4),
			Kind:            derefText(row.s5),
			State:           derefText(row.s6),
			RequestedAt:     derefTime(row.ts1),
			ExpiresAt:       derefTime(row.ts2),
			RequestedIP:     derefText(row.s7),
			IntervalSeconds: derefInt(row.i1),
			LastPollAt:      row.ts3,
			PollsCount:      derefInt(row.i2),
			DecidedAt:       row.ts4,
			DecidedBy:       derefText(row.s8),
			DecisionNote:    derefText(row.s9),
			ReplaceActive:   row.b1,
			DeliveredAt:     row.ts5,
		})
	case "handoff":
		appendForYouMainHandoff(row, now, out)
	case "alert":
		out.ProjectAlerts = append(out.ProjectAlerts, uiports.UIProjectAlert{
			ID:             row.id1,
			RepositoryID:   row.id2,
			RepositoryKey:  derefText(row.s1),
			RepositoryName: derefText(row.s2),
			Spaces:         row.arr1,
			AllSpaces:      row.b1,
			Kind:           derefText(row.s3),
			BaseVersion:    row.i1,
			NewVersion:     row.i2,
			ActorLabel:     derefText(row.s4),
			Reason:         derefText(row.s5),
			CreatedAt:      derefTime(row.ts1),
		})
	case "drift":
		out.Drifts = append(out.Drifts, uiports.UIProjectDrift{
			ID:             row.id1,
			RepositoryID:   row.id2,
			RepositoryKey:  derefText(row.s1),
			RepositoryName: derefText(row.s2),
			Spaces:         row.arr1,
			AllSpaces:      row.b1,
			MachineID:      row.id3,
			MachineName:    derefText(row.s3),
			Kind:           derefText(row.s4),
			Subject:        derefText(row.s5),
			Summary:        derefText(row.s6),
			DetectedAt:     derefTime(row.ts1),
		})
	}
	return false, nil
}

func (r *UIRepo) appendForYouMainRequest(
	row forYouMainScanRow,
	userID int64,
	state *forYouMainScanState,
) error {
	confs, err := decodeCardInts(row.j2)
	if err != nil {
		return fmt.Errorf("decode confidences of request %d: %w", row.id1, err)
	}
	threadSubject, err := r.crypto.readThreadText(row.id2, "subject", row.tk1, derefText(row.s1))
	if err != nil {
		return fmt.Errorf("open thread %d subject: %w", row.id2, err)
	}
	authorType := derefText(row.s2)
	content := strings.Trim(derefText(row.s8), " ")
	if content == "" {
		content = strings.Trim(derefText(row.s9), " ")
	}
	mode := apiv3.QuestionAnswerModeAny
	if row.b3 {
		mode = apiv3.QuestionAnswerModeEach
	}
	item := uiports.UIPendingRequest{
		MessageID:         row.id1,
		ThreadID:          row.id2,
		ThreadSubject:     threadSubject,
		AuthorHandle:      forYouAuthorHandle(row.id3, row.b1, derefText(row.s4), authorType, derefText(row.s10), row.b2),
		AuthorAgentType:   authorType,
		AuthorSessionCode: row.s5,
		AuthorSessionRole: row.s6,
		AuthorRepo:        row.s7,
		Content:           content,
		Summary:           derefText(row.s9),
		Options:           row.j1,
		Recommended:       row.i2,
		CreatedAt:         derefTime(row.ts1),
		ReceivedAt:        row.ts2,
		StartedAt:         row.ts3,
		ETAMinutes:        row.i1,
		RemindAt:          row.ts4,
		Confidences:       confs,
		Stakes:            derefText(row.s11),
		ProjectName:       derefText(row.s12),
		ColorSlot:         row.i3,
		ColorHex:          derefText(row.s13),
		AnswerMode:        mode,
	}
	if row.ts5 != nil {
		state.answeredAtByMsg[row.id1] = row.ts5
	}
	if row.id3 > 0 && row.id4 > 0 && row.id4 != userID && !row.b1 && !domain.IsHumanAgentType(authorType) && !domain.IsGuestAgentType(authorType) {
		state.foreignReqs = append(state.foreignReqs, forYouPendingReqMeta{
			idx:       len(state.out.PendingRequests),
			agentID:   row.id3,
			teamID:    row.opt1,
			agentType: authorType,
			ownerName: derefText(row.s3),
		})
		state.foreignAgentIDs = append(state.foreignAgentIDs, row.id3)
	}
	state.out.PendingRequests = append(state.out.PendingRequests, item)
	return nil
}

func appendForYouMainHandoff(row forYouMainScanRow, now time.Time, out *uiports.UIForYouData) {
	if len(out.UnseenHandoffs) >= forYouUnseenHandoffsMax {
		return
	}
	item := uiports.UIUnseenHandoff{
		ID:                    row.id1,
		SessionID:             row.id2,
		SessionCode:           derefText(row.s1),
		State:                 derefText(row.s2),
		TriggerKind:           derefText(row.s3),
		Reason:                derefText(row.s4),
		RequestedAt:           derefTime(row.ts1),
		AbandonedAt:           row.ts2,
		DoneAt:                row.ts3,
		SeenAt:                row.ts4,
		SessionEnded:          row.b1,
		LaterHandoffSucceeded: row.b2,
		SuccessorSessionID:    row.opt1,
		SuccessorEnded:        row.b3,
		SuccessorWorked:       row.b4,
		ActionID:              row.id3,
		AbandonCause:          derefText(row.s5),
	}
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
		return
	}
	item.Silent = dec.Silent
	out.UnseenHandoffs = append(out.UnseenHandoffs, item)
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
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
		       m.id, m.thread_id, t.subject, t.content_key_id, t.team_id,
		       COALESCE(aa.id, 0), COALESCE(aa.agent_type, ''),
		       COALESCE(aa.user_id, am.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, ''),
		       (gw.id IS NOT NULL) AS is_guest,
		       CASE WHEN aa.id IS NULL THEN '' WHEN gw.id IS NOT NULL THEN gw.name ELSE aa.name END,
		       COALESCE(am.name, ''),
		       COALESCE(am.owner_user_id IS NOT NULL AND am.owner_user_id <> $1, FALSE),
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN s.code
		         ELSE NULL
		       END,
		       s.role,
		       CASE
		         WHEN am.owner_user_id = $1 OR am.owner_user_id IS NULL THEN NULLIF(aa.repo, '')
		         ELSE NULL
		       END,
		       m.content,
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

func forYouAuthorHandle(authorID int64, isGuest bool, name, agentType, machine string, machineHidden bool) string {
	switch {
	case authorID == 0:
		return ""
	case isGuest:
		return name
	default:
		return domain.FormatViewedAgentHandle(name, machine, agentType == domain.AgentTypeHuman, machineHidden)
	}
}

// scanForYouQuestion reads forYouQuestionColumnsSQL, then the columns of extra.
// The meta is set when the author is another person's agent, whose name the
// caller replaces with the public one.
func (r *UIRepo) scanForYouQuestion(row pgx.Rows, userID int64, extra ...any) (uiports.UIPendingRequest, *forYouPendingReqMeta, error) {
	var (
		item          uiports.UIPendingRequest
		threadKeyID   *string
		summary       *string
		teamID        *int64
		authorID      int64
		authorType    string
		authorOwner   int64
		ownerName     string
		isGuest       bool
		authorName    string
		machine       string
		machineHidden bool
		confidences   []byte
		stakes        *string
		projectName   *string
		colorHex      *string
	)
	dest := []any{
		&item.MessageID, &item.ThreadID, &item.ThreadSubject, &threadKeyID, &teamID,
		&authorID, &authorType, &authorOwner, &ownerName, &isGuest,
		&authorName, &machine, &machineHidden, &item.AuthorSessionCode, &item.AuthorSessionRole, &item.AuthorRepo,
		&item.Content, &summary, &item.Options,
		&item.Recommended, &item.CreatedAt,
		&item.ReceivedAt, &item.StartedAt, &item.ETAMinutes, &item.RemindAt,
		&confidences, &stakes, &projectName, &item.ColorSlot, &colorHex,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return item, nil, fmt.Errorf("scan pending request: %w", err)
	}
	var err error
	if item.ThreadSubject, err = r.crypto.readThreadText(item.ThreadID, "subject", threadKeyID, item.ThreadSubject); err != nil {
		return item, nil, fmt.Errorf("open thread %d subject: %w", item.ThreadID, err)
	}
	item.AuthorHandle = forYouAuthorHandle(authorID, isGuest, authorName, authorType, machine, machineHidden)
	confs, err := decodeCardInts(confidences)
	if err != nil {
		return item, nil, fmt.Errorf("decode confidences of request %d: %w", item.MessageID, err)
	}
	item.Confidences = confs
	item.Stakes = derefText(stakes)
	item.ProjectName = derefText(projectName)
	item.ColorHex = derefText(colorHex)
	item.Summary = derefText(summary)
	trimmedContent := strings.Trim(item.Content, " ")
	if trimmedContent == "" {
		trimmedContent = strings.Trim(item.Summary, " ")
	}
	item.Content = trimmedContent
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
		       COALESCE(h.action_id, 0) AS action_id, COALESCE(h.abandon_cause, '') AS abandon_cause,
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
