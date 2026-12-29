package postgres

import (
	"context"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.DecisionRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) InsertDecisionRecord(ctx context.Context, in messagingports.CreateDecisionRecordParams) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	sealed, err := r.crypto.sealDecisionForThread(ctx, querier, in.ThreadID, in.Text)
	if err != nil {
		return 0, err
	}
	var decID int64
	if err := querier.QueryRow(ctx, `
		INSERT INTO decisions (
			thread_id, kind, text, said_by_human, author_agent, session_id,
			message_id, said_by_agent, created_at, content_key_id, search_marks
		)
		VALUES ($1, 'decision', $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`, in.ThreadID, sealed.text, in.SaidByHuman, in.AuthorAgent, in.SessionID, in.MessageID, in.SaidByAgent, in.CreatedAt, sealed.keyID, sealed.searchMarks).Scan(&decID); err != nil {
		return 0, fmt.Errorf("create decision: %w", err)
	}
	return decID, nil
}

func (r *MessagingRepo) GetCitedMessage(ctx context.Context, messageID int64) (domain.CitedMessage, error) {
	var out domain.CitedMessage
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT m.thread_id, `+automaticAnswerSQL("m.id")+`
		    OR EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.message_id = m.id AND aa.status = 'sent')
		FROM messages m WHERE m.id = $1
	`, messageID).Scan(&out.ThreadID, &out.Automatic)
	if err != nil {
		return out, fmt.Errorf("read cited message %d: %w", messageID, err)
	}
	return out, nil
}

func (r *MessagingRepo) GetParticipantReadsFrom(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error) {
	var readsFrom int64
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
			SELECT COALESCE(MIN(reads_from), 0)
			FROM thread_participants
			WHERE thread_id = $1 AND agent_id = $2
			  AND (session_id IS NULL OR session_id = $3)
		`, threadID, agentID, sessionID).Scan(&readsFrom); err != nil {
		return 0, fmt.Errorf("load participant reads_from for thread %d: %w", threadID, err)
	}
	return readsFrom, nil
}

func (r *MessagingRepo) GetThreadMandateSpeakerInfo(ctx context.Context, threadID int64) (messagingports.ThreadMandateSpeakerInfo, error) {
	var info messagingports.ThreadMandateSpeakerInfo
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT mandate_holder, mandate_session, owner_user_id
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&info.MandateHolder, &info.MandateSession, &info.OwnerUserID); err != nil {
		return messagingports.ThreadMandateSpeakerInfo{}, fmt.Errorf("load thread mandate %d: %w", threadID, err)
	}
	return info, nil
}

func (r *MessagingRepo) ListParticipantsForDecision(ctx context.Context, threadID int64) ([]messagingports.DecisionParticipantRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT DISTINCT a.id, a.name, a.agent_type, COALESCE(m.name, '')
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = tp.session_id
		WHERE tp.thread_id = $1
		  AND (tp.session_id IS NULL OR s.ended_at IS NULL)
		ORDER BY a.id ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread participants for decision: %w", err)
	}
	defer rows.Close()
	var out []messagingports.DecisionParticipantRow
	for rows.Next() {
		var row messagingports.DecisionParticipantRow
		if err := rows.Scan(&row.AgentID, &row.AgentName, &row.AgentType, &row.MachineName); err != nil {
			return nil, fmt.Errorf("scan participant for decision: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *MessagingRepo) ListOwnerHumanSpeakers(ctx context.Context, ownerUserID int64) ([]messagingports.DecisionHumanSpeaker, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT a.id, a.name
		FROM agents a
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE a.agent_type = 'human'
		  AND COALESCE(a.user_id, m.owner_user_id) = $1
		ORDER BY a.id ASC
	`, ownerUserID)
	if err != nil {
		return nil, nil
	}
	defer rows.Close()
	var out []messagingports.DecisionHumanSpeaker
	for rows.Next() {
		var aid int64
		var aName string
		if rows.Scan(&aid, &aName) == nil {
			out = append(out, messagingports.DecisionHumanSpeaker{ID: aid, Name: aName, Handle: domain.FormatHumanHandle(strings.ToLower(aName))})
		}
	}
	return out, nil
}
