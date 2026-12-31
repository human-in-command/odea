package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var (
	_ uiports.AutoAnswerRepository         = (*UIRepo)(nil)
	_ uiports.AutoAnswerSettingsRepository = (*UIRepo)(nil)
	_ workerports.AutoAnswerRepository     = (*WorkerRepo)(nil)
)

// askedHumansSQL lists, for the card m, the people it still waits for.
var askedHumansSQL = `
	SELECT COALESCE(ha.user_id, hm.owner_user_id) AS user_id, ha.id AS agent_id, ha.name AS name, rs.id AS rank
	FROM request_statuses rs
	JOIN agents ha ON ha.id = rs.agent_id AND ha.agent_type = 'human'
	LEFT JOIN machines hm ON hm.id = ha.machine_id
	WHERE rs.message_id = m.id AND ` + openRequestRowSQL("m", "rs") + ``

// autoAnswerFactsSQL reads the facts of the cards $1. The participants are the
// thread's and the card's recipients.
var autoAnswerFactsSQL = `
	SELECT m.id, m.thread_id, t.state, t.owner_user_id, t.team_id,
	       COALESCE(asked.user_id, 0), COALESCE(asked.agent_id, 0), m.created_at,
	       m.options, m.content_key_id, m.recommended, m.confidences, COALESCE(m.stakes, ''), m.answer_mode,
	       m.kind = 'request' AND m.answered_at IS NULL AND m.withdrawn_at IS NULL AND m.deleted_at IS NULL,
	       EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = m.id)
	         OR EXISTS (SELECT 1 FROM question_reminders qr WHERE qr.message_id = m.id),
	       m.expires_at IS NOT NULL,
	       COALESCE(u.auto_answer_threshold, ''), u.auto_answer_threshold_set_at,
	       pr.id, COALESCE(pr.auto_answer_threshold, ''), pr.auto_answer_threshold_set_at,
	       COALESCE(au.user_id, aum.owner_user_id, 0), COALESCE(au.agent_type, ''),
	       EXISTS (SELECT 1 FROM gateways g WHERE g.agent_id = m.author_agent AND g.thread_id = m.thread_id),
	       COALESCE(au.id, 0), m.author_session,
	       COALESCE((
	         SELECT json_agg(json_build_object(
	           'user_id', COALESCE(pa.user_id, pm.owner_user_id, 0),
	           'agent_type', pa.agent_type,
	           'gateway', EXISTS (SELECT 1 FROM gateways g WHERE g.agent_id = pa.id AND g.thread_id = m.thread_id),
	           'team_member', EXISTS (
	             SELECT 1 FROM team_members tm
	             JOIN teams team ON team.id = tm.team_id
	             LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
	             WHERE tm.team_id = t.team_id AND tm.user_id = COALESCE(pa.user_id, pm.owner_user_id)
	               AND COALESCE(mb.role, 'member') <> 'guest')))
	         FROM agents pa
	         LEFT JOIN machines pm ON pm.id = pa.machine_id
	         WHERE pa.id IN (
	           SELECT tp.agent_id FROM thread_participants tp WHERE tp.thread_id = m.thread_id
	           UNION SELECT r.agent_id FROM request_statuses r WHERE r.message_id = m.id)
	       ), '[]'::json)
	FROM messages m
	JOIN threads t ON t.id = m.thread_id
	LEFT JOIN LATERAL (` + askedHumansSQL + ` ORDER BY rank LIMIT 1) asked ON TRUE
	LEFT JOIN users u ON u.id = asked.user_id
	LEFT JOIN repositories pm ON pm.id = m.project_id
	LEFT JOIN repositories pr ON pr.id = COALESCE(pm.merged_into_id, pm.id) AND pr.owner_user_id = asked.user_id
	LEFT JOIN agents au ON au.id = m.author_agent
	LEFT JOIN machines aum ON aum.id = au.machine_id
	WHERE m.id = ANY($1::bigint[])`

func loadAutoAnswerFacts(ctx context.Context, q Querier, requestIDs []int64, enc contentCrypto) (map[int64]domain.AutoAnswerFacts, error) {
	out := make(map[int64]domain.AutoAnswerFacts, len(requestIDs))
	if len(requestIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, autoAnswerFactsSQL, requestIDs)
	if err != nil {
		return nil, fmt.Errorf("query auto answer facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			f                                   domain.AutoAnswerFacts
			options, confidences, participants  []byte
			contentKeyID                        *string
			stakes, answerMode, global, project string
			globalSetAt, projectSetAt           *time.Time
			projectID                           *int64
		)
		if err := rows.Scan(
			&f.RequestID, &f.ThreadID, &f.ThreadState, &f.ThreadOwnerUserID, &f.ThreadTeamID,
			&f.AskedUserID, &f.HumanAgentID, &f.CreatedAt,
			&options, &contentKeyID, &f.Recommended, &confidences, &stakes, &answerMode, &f.Pending, &f.Held, &f.Timed,
			&global, &globalSetAt, &projectID, &project, &projectSetAt,
			&f.AuthorUserID, &f.AuthorAgentType, &f.AuthorGateway, &f.AuthorAgentID, &f.AuthorSessionID,
			&participants,
		); err != nil {
			return nil, fmt.Errorf("scan auto answer facts: %w", err)
		}
		if options, err = enc.openMessageJSON(f.ThreadID, "options", contentKeyID, options); err != nil {
			return nil, err
		}
		// Unreadable options or confidences leave the card without them, so
		// with the person.
		if len(options) > 0 && json.Unmarshal(options, &f.Options) != nil {
			f.Options = nil
		}
		if len(confidences) > 0 && json.Unmarshal(confidences, &f.Confidences) != nil {
			f.Confidences = nil
		}
		if err := json.Unmarshal(participants, &f.Participants); err != nil {
			return nil, fmt.Errorf("decode participants of card %d: %w", f.RequestID, err)
		}
		f.Stakes = apiv3.CardStakes(stakes)
		f.AnswerMode = apiv3.QuestionAnswerMode(answerMode).Effective()
		f.Global = autoAnswerSetting(global, globalSetAt)
		if projectID != nil {
			p := autoAnswerSetting(project, projectSetAt)
			f.ProjectID = projectID
			f.Project = &p
		}
		out[f.RequestID] = f
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auto answer facts: %w", err)
	}
	return out, nil
}

func autoAnswerSetting(threshold string, setAt *time.Time) domain.AutoAnswerSetting {
	s := domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThreshold(threshold)}
	if setAt != nil {
		s.SetAt = *setAt
	}
	return s
}

// ListAutoAnswerCandidates implements workerports.AutoAnswerRepository.
func (r *WorkerRepo) ListAutoAnswerCandidates(ctx context.Context, createdBefore time.Time, limit int) ([]int64, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT m.id
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		WHERE m.kind = 'request' AND m.confidences IS NOT NULL AND m.stakes = 'none'
		  AND m.answer_mode = 'any' AND m.expires_at IS NULL
		  AND m.answered_at IS NULL AND m.withdrawn_at IS NULL AND m.deleted_at IS NULL
		  AND m.created_at <= $1 AND t.state = 'open'
		  AND NOT EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = m.id)
		  AND NOT EXISTS (SELECT 1 FROM question_reminders qr WHERE qr.message_id = m.id)
		  AND EXISTS (
		    SELECT 1 FROM (`+askedHumansSQL+`) asked
		    JOIN users u ON u.id = asked.user_id
		    LEFT JOIN repositories pm ON pm.id = m.project_id
		    LEFT JOIN repositories pr ON pr.id = COALESCE(pm.merged_into_id, pm.id) AND pr.owner_user_id = u.id
		    WHERE COALESCE(pr.auto_answer_threshold, u.auto_answer_threshold, 'never') <> 'never')
		ORDER BY m.id DESC
		LIMIT $2
	`, createdBefore, limit)
	if err != nil {
		return nil, fmt.Errorf("query auto answer candidates: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// lockPendingCard locks a card that still waits for its answer, and returns its
// thread. It reports false when the card no longer waits.
func lockPendingCard(ctx context.Context, tx pgx.Tx, requestID int64) (int64, bool, error) {
	var threadID int64
	err := tx.QueryRow(ctx, `
		SELECT thread_id FROM messages
		WHERE id = $1 AND answered_at IS NULL AND withdrawn_at IS NULL AND deleted_at IS NULL
		FOR UPDATE
	`, requestID).Scan(&threadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("lock card %d: %w", requestID, err)
	}
	return threadID, true, nil
}

// lockAutoAnswerSettings holds the thread and the thresholds still until the
// answer is written.
func lockAutoAnswerSettings(ctx context.Context, tx pgx.Tx, requestID, threadID int64) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM threads WHERE id = $1 FOR UPDATE`, threadID); err != nil {
		return fmt.Errorf("lock thread %d: %w", threadID, err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM users u
		WHERE u.id IN (SELECT asked.user_id FROM messages m, LATERAL (`+askedHumansSQL+`) asked WHERE m.id = $1)
		FOR SHARE
	`, requestID); err != nil {
		return fmt.Errorf("lock global threshold of card %d: %w", requestID, err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM repositories WHERE id = (
		  SELECT COALESCE(pm.merged_into_id, pm.id) FROM messages m
		  JOIN repositories pm ON pm.id = m.project_id WHERE m.id = $1
		) FOR SHARE
	`, requestID); err != nil {
		return fmt.Errorf("lock project threshold of card %d: %w", requestID, err)
	}
	return nil
}

// SendAutoAnswerTx implements workerports.AutoAnswerRepository.
func (r *WorkerRepo) SendAutoAnswerTx(ctx context.Context, requestID int64, decide func(domain.AutoAnswerFacts) (domain.AutoAnswerSend, bool)) (domain.AutoAnswerSent, bool, error) {
	none := domain.AutoAnswerSent{}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return none, false, fmt.Errorf("begin auto answer tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	threadID, pending, err := lockPendingCard(ctx, tx, requestID)
	if err != nil || !pending {
		return none, false, err
	}
	if err := lockAutoAnswerSettings(ctx, tx, requestID, threadID); err != nil {
		return none, false, err
	}
	facts, err := loadAutoAnswerFacts(ctx, tx, []int64{requestID}, r.crypto)
	if err != nil {
		return none, false, err
	}
	f, ok := facts[requestID]
	if !ok {
		return none, false, nil
	}
	send, ok := decide(f)
	if !ok {
		return none, false, nil
	}
	options, err := json.Marshal([]int{send.Option})
	if err != nil {
		return none, false, fmt.Errorf("encode auto answer option: %w", err)
	}
	outcome, err := answerQuestionInTx(ctx, tx, uiports.AnswerUIQuestionTxParams{
		RequestID:         requestID,
		ThreadID:          f.ThreadID,
		ThreadOwnerUserID: f.ThreadOwnerUserID,
		ThreadTeamID:      f.ThreadTeamID,
		HumanAgentID:      f.HumanAgentID,
		UserID:            f.AskedUserID,
		OptionsJSON:       options,
		MessageContent:    send.Content,
		ResultSummary:     send.Result,
		Now:               send.Now,
	}, domain.MessageEventAnswerAutomatic, send.EventData, r.crypto)
	if err != nil || outcome.AlreadyResolved || outcome.NotRecipient {
		return none, false, err
	}
	replyID := outcome.ReplyMessageID
	tag, err := tx.Exec(ctx, `
		INSERT INTO auto_answers (message_id, status, option, answer_message_id, planned_at, sent_at)
		VALUES ($1, 'sent', $2, $3, $4, $5)
		ON CONFLICT (message_id) DO NOTHING
	`, requestID, send.Option, replyID, send.PlannedAt, send.Now)
	if err != nil {
		return none, false, fmt.Errorf("record auto answer of card %d: %w", requestID, err)
	}
	if tag.RowsAffected() == 0 {
		return none, false, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return none, false, fmt.Errorf("commit auto answer tx: %w", err)
	}
	return domain.AutoAnswerSent{
		RequestID:       requestID,
		ThreadID:        f.ThreadID,
		ReplyMessageID:  replyID,
		Content:         send.Content,
		AuthorSessionID: f.AuthorSessionID,
	}, true, nil
}

// autoAnswerSettingsSQL reads the thresholds of the person $2 for the card $1. It
// does not depend on the card still waiting: a sent answer keeps its governing
// setting for the correction.
const autoAnswerSettingsSQL = `
	SELECT COALESCE(u.auto_answer_threshold, ''), u.auto_answer_threshold_set_at,
	       pr.id, COALESCE(pr.auto_answer_threshold, ''), pr.auto_answer_threshold_set_at
	FROM users u
	LEFT JOIN messages m ON m.id = $1
	LEFT JOIN repositories pm ON pm.id = m.project_id
	LEFT JOIN repositories pr ON pr.id = COALESCE(pm.merged_into_id, pm.id) AND pr.owner_user_id = u.id
	WHERE u.id = $2`

// LoadAutoAnswerSettings implements uiports.AutoAnswerRepository.
func (r *UIRepo) LoadAutoAnswerSettings(ctx context.Context, requestID, userID int64) (domain.AutoAnswerFacts, error) {
	var (
		f                         domain.AutoAnswerFacts
		global, project           string
		globalSetAt, projectSetAt *time.Time
		projectID                 *int64
	)
	err := r.q(ctx).QueryRow(ctx, autoAnswerSettingsSQL, requestID, userID).Scan(
		&global, &globalSetAt, &projectID, &project, &projectSetAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, domain.ErrNotFound
	}
	if err != nil {
		return f, fmt.Errorf("read auto answer settings of card %d: %w", requestID, err)
	}
	f.Global = autoAnswerSetting(global, globalSetAt)
	if projectID != nil {
		p := autoAnswerSetting(project, projectSetAt)
		f.ProjectID = projectID
		f.Project = &p
	}
	return f, nil
}

// LoadAutoAnswerFacts implements uiports.AutoAnswerRepository.
func (r *UIRepo) LoadAutoAnswerFacts(ctx context.Context, requestIDs []int64) (map[int64]domain.AutoAnswerFacts, error) {
	return loadAutoAnswerFacts(ctx, r.q(ctx), requestIDs, r.crypto)
}

// HoldAutoAnswerTx implements uiports.AutoAnswerRepository.
func (r *UIRepo) HoldAutoAnswerTx(ctx context.Context, requestID int64, plannedAt time.Time) (apiv3.AutoAnswerStatus, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", false, fmt.Errorf("begin hold tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The card lock orders this hold with a sending worker: whoever comes
	// second sees what the first wrote.
	_, pending, err := lockPendingCard(ctx, tx, requestID)
	if err != nil {
		return "", false, err
	}
	if pending {
		if _, err := tx.Exec(ctx, `
			INSERT INTO auto_answers (message_id, status, planned_at) VALUES ($1, 'held', $2)
			ON CONFLICT (message_id) DO NOTHING
		`, requestID, plannedAt); err != nil {
			return "", false, fmt.Errorf("hold card %d: %w", requestID, err)
		}
	}
	var status apiv3.AutoAnswerStatus
	err = tx.QueryRow(ctx, `SELECT status FROM auto_answers WHERE message_id = $1`, requestID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read auto answer of card %d: %w", requestID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, fmt.Errorf("commit hold tx: %w", err)
	}
	return status, true, nil
}

// GetAutoAnswerThreshold implements uiports.AutoAnswerRepository.
func (r *UIRepo) GetAutoAnswerThreshold(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error) {
	var (
		threshold string
		setAt     *time.Time
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT COALESCE(auto_answer_threshold, 'never'), auto_answer_threshold_set_at FROM users WHERE id = $1
	`, userID).Scan(&threshold, &setAt)
	if err != nil {
		return domain.AutoAnswerSetting{}, fmt.Errorf("read auto answer threshold of user %d: %w", userID, err)
	}
	return autoAnswerSetting(threshold, setAt), nil
}

// SetAutoAnswerThreshold implements uiports.AutoAnswerRepository.
func (r *UIRepo) SetAutoAnswerThreshold(ctx context.Context, userID int64, threshold apiv3.AutoAnswerThreshold, now time.Time) error {
	if _, err := r.q(ctx).Exec(ctx, `
		UPDATE users SET auto_answer_threshold = $2, auto_answer_threshold_set_at = $3
		WHERE id = $1 AND COALESCE(auto_answer_threshold, 'never') <> $2
	`, userID, threshold, now); err != nil {
		return fmt.Errorf("set auto answer threshold of user %d: %w", userID, err)
	}
	return nil
}

// CountAutoAnswerFigures implements uiports.AutoAnswerRepository.
func (r *UIRepo) CountAutoAnswerFigures(ctx context.Context, userID int64, minConfidence int) (apiv3.AutoAnswerFigures, error) {
	return countAutoAnswerFigures(ctx, r.q(ctx), userID, nil, minConfidence)
}

// countAutoAnswerFigures counts what the person chose on the cards at or above
// minConfidence that they answered themselves: all of their cards, or only those
// of the project projectID (a merged project counts with the one it merged into).
func countAutoAnswerFigures(ctx context.Context, q Querier, userID int64, projectID *int64, minConfidence int) (apiv3.AutoAnswerFigures, error) {
	var out apiv3.AutoAnswerFigures
	err := q.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE m.answer_options = '[0]'::jsonb),
		       COUNT(*) FILTER (WHERE m.answer_options <> '[0]'::jsonb),
		       COUNT(*) FILTER (WHERE m.answer_options IS NULL)
		FROM messages m
		JOIN agents ha ON ha.id = m.answered_by AND ha.agent_type = 'human'
		LEFT JOIN machines hm ON hm.id = ha.machine_id
		WHERE COALESCE(ha.user_id, hm.owner_user_id) = $1
		  AND m.answer_mode = 'any'
		  AND m.answered_at IS NOT NULL AND m.stakes = 'none' AND m.recommended = 0
		  AND (m.confidences ->> 0)::int >= $2
		  AND ($3::bigint IS NULL OR m.project_id IN (
		    SELECT id FROM repositories WHERE id = $3 OR merged_into_id = $3))
		  AND NOT EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = m.id AND aa.status <> 'held')
	`, userID, minConfidence, projectID).Scan(&out.Option1, &out.OtherOption, &out.TextOnly)
	if err != nil {
		return apiv3.AutoAnswerFigures{}, fmt.Errorf("count auto answer figures: %w", err)
	}
	return out, nil
}

// GetAutoAnswerRecord implements uiports.AutoAnswerRepository.
func (r *UIRepo) GetAutoAnswerRecord(ctx context.Context, requestID int64) (domain.AutoAnswerRecord, error) {
	var (
		rec      domain.AutoAnswerRecord
		option   *int
		answerID *int64
		sentAt   *time.Time
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT aa.status, aa.option, aa.answer_message_id, aa.sent_at, m.author_session
		FROM auto_answers aa
		JOIN messages m ON m.id = aa.message_id
		WHERE aa.message_id = $1
	`, requestID).Scan(&rec.Status, &option, &answerID, &sentAt, &rec.AuthorSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return rec, domain.ErrNotFound
	}
	if err != nil {
		return rec, fmt.Errorf("read auto answer of card %d: %w", requestID, err)
	}
	if option != nil {
		rec.Option = *option
	}
	if answerID != nil {
		rec.AnswerMessageID = *answerID
	}
	if sentAt != nil {
		rec.SentAt = *sentAt
	}
	return rec, nil
}

// sessionLineSQL is the session $1 and its successors.
const sessionLineSQL = `
	WITH RECURSIVE line(id) AS (
		SELECT $1::bigint
		UNION
		SELECT h.successor_session_id FROM handoffs h
		JOIN line ON h.session_id = line.id
		WHERE h.successor_session_id IS NOT NULL
	)`

// LoadAutoAnswerCorrectionFacts implements uiports.AutoAnswerRepository.
func (r *UIRepo) LoadAutoAnswerCorrectionFacts(ctx context.Context, requestID int64, rec domain.AutoAnswerRecord) (apiv3.AutoAnswerCorrectionFacts, error) {
	out := apiv3.AutoAnswerCorrectionFacts{RequestID: requestID, Status: rec.Status, Decisions: []apiv3.AutoAnswerCitingDecision{}}
	err := r.q(ctx).QueryRow(ctx, sessionLineSQL+`
		SELECT
		  EXISTS (SELECT 1 FROM thread_receipts tr
		          JOIN messages card ON card.id = $2
		          WHERE tr.thread_id = card.thread_id AND tr.session_id IN (SELECT id FROM line)
		            AND tr.received_upto >= $3),
		  (SELECT COUNT(*) FROM messages m
		   WHERE m.author_session IN (SELECT id FROM line) AND m.id > $3 AND m.deleted_at IS NULL),
		  (SELECT COUNT(*) FROM actions ac
		   WHERE ac.requester_session_id IN (SELECT id FROM line)
		     AND ac.type = $5
		     AND ac.requested_at >= $4),
		  NOT EXISTS (SELECT 1 FROM sessions s WHERE s.id IN (SELECT id FROM line) AND s.ended_at IS NULL)
		  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id IN (SELECT id FROM line) AND h.state = 'hibernated')
	`, rec.AuthorSessionID, requestID, rec.AnswerMessageID, rec.SentAt, domain.ActionTypeSessionSpawn).Scan(
		&out.Received, &out.AgentMessages, &out.LaunchedSessions, &out.NobodyWillRead)
	if err != nil {
		return out, fmt.Errorf("load correction facts of card %d: %w", requestID, err)
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, thread_id, text, content_key_id FROM decisions WHERE message_id IN ($1, $2) ORDER BY id
	`, requestID, rec.AnswerMessageID)
	if err != nil {
		return out, fmt.Errorf("query decisions citing card %d: %w", requestID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			item  apiv3.AutoAnswerCitingDecision
			keyID *string
		)
		if err := rows.Scan(&item.ID, &item.ThreadID, &item.Text, &keyID); err != nil {
			return out, fmt.Errorf("scan decision citing card %d: %w", requestID, err)
		}
		if item.Text, err = r.crypto.readContentText(domain.ThreadContentScope("decisions", "text", item.ThreadID), keyID, item.Text); err != nil {
			return out, fmt.Errorf("open decision %d text: %w", item.ID, err)
		}
		out.Decisions = append(out.Decisions, item)
	}
	return out, rows.Err()
}

// CorrectAutoAnswerTx implements uiports.AutoAnswerRepository.
func (r *UIRepo) CorrectAutoAnswerTx(ctx context.Context, p uiports.CorrectAutoAnswerParams) (int64, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("begin correction tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE auto_answers SET status = 'corrected', corrected_at = $2
		WHERE message_id = $1 AND status = 'sent'
	`, p.RequestID, p.Now)
	if err != nil {
		return 0, false, fmt.Errorf("correct auto answer of card %d: %w", p.RequestID, err)
	}
	if tag.RowsAffected() == 0 {
		return 0, false, nil
	}
	if err := r.updateCorrectedRequestStatusInTx(ctx, tx, p.ThreadID, p.RequestID, p.HumanAgentID, p.ResultSummary); err != nil {
		return 0, false, err
	}
	sealed, err := r.crypto.sealMessageFields(messageContentInput{
		threadID:    p.ThreadID,
		ownerUserID: p.ThreadOwnerUserID,
		teamID:      p.ThreadTeamID,
		kind:        domain.MessageKindMessage,
		content:     p.MessageContent,
		eventData:   p.EventDataJSON,
	})
	if err != nil {
		return 0, false, err
	}
	var messageID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, reply_to, event, event_data, created_at, content_key_id, search_marks)
		VALUES ($1, $2, $3, 'message', $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`, p.ThreadID, p.ThreadOwnerUserID, p.ThreadTeamID, p.HumanAgentID, sealed.content, p.RequestID,
		domain.MessageEventAnswerCorrected, sealed.eventData, p.Now, sealed.contentKeyID, sealed.searchMarks).Scan(&messageID); err != nil {
		return 0, false, fmt.Errorf("insert correction message: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE threads SET last_message_id = $1, last_activity_at = $2 WHERE id = $3
	`, messageID, p.Now, p.ThreadID); err != nil {
		return 0, false, fmt.Errorf("update thread %d last activity: %w", p.ThreadID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, fmt.Errorf("commit correction tx: %w", err)
	}
	return messageID, true, nil
}

func (r *UIRepo) updateCorrectedRequestStatusInTx(ctx context.Context, tx pgx.Tx, threadID, requestID, humanAgentID int64, resultSummary string) error {
	rows, err := tx.Query(ctx, `
		SELECT id, answer_text, content_key_id FROM request_statuses
		WHERE message_id = $1 AND agent_id = $2 ORDER BY id ASC FOR UPDATE
	`, requestID, humanAgentID)
	if err != nil {
		return fmt.Errorf("lock request status of card %d: %w", requestID, err)
	}
	type lockedStatus struct {
		id         int64
		answerText *string
	}
	var locked []lockedStatus
	for rows.Next() {
		var item lockedStatus
		var storedAns, storedKeyID *string
		if scanErr := rows.Scan(&item.id, &storedAns, &storedKeyID); scanErr != nil {
			rows.Close()
			return fmt.Errorf("scan request status of card %d: %w", requestID, scanErr)
		}
		plainAns, openErr := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), storedKeyID, storedAns)
		if openErr != nil {
			rows.Close()
			return fmt.Errorf("open request status %d answer_text: %w", item.id, openErr)
		}
		item.answerText = plainAns
		locked = append(locked, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate request status of card %d: %w", requestID, err)
	}
	for _, item := range locked {
		sealed, sealErr := r.crypto.sealRequestStatusFields(threadID, &resultSummary, item.answerText)
		if sealErr != nil {
			return sealErr
		}
		if _, err := tx.Exec(ctx, `
			UPDATE request_statuses SET result = $1, answer_text = $2, content_key_id = $3 WHERE id = $4
		`, sealed.result, sealed.answerText, sealed.keyID, item.id); err != nil {
			return fmt.Errorf("update result of card %d: %w", requestID, err)
		}
	}
	return nil
}
