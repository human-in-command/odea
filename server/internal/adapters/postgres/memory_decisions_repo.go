package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/shared/apiv3"
)

var _ memoryports.DecisionRecords = (*MemoryDecisionsRepo)(nil)

// MemoryDecisionsRepo reads stored decisions for the memory decision source.
type MemoryDecisionsRepo struct {
	pool       *pgxpool.Pool
	secretKeys domain.SecretKeyRing
}

// NewMemoryDecisionsRepo creates a MemoryDecisionsRepo.
func NewMemoryDecisionsRepo(pool *pgxpool.Pool, secretKeys domain.SecretKeyRing) *MemoryDecisionsRepo {
	return &MemoryDecisionsRepo{pool: pool, secretKeys: secretKeys}
}

// SessionProject implements memoryports.DecisionRecords.
func (r *MemoryDecisionsRepo) SessionProject(ctx context.Context, sessionID int64) (domain.SessionProjectInput, error) {
	return loadSessionProjectInput(ctx, QuerierFromContext(ctx, r.pool), sessionID)
}

// Projects implements memoryports.DecisionRecords.
func (r *MemoryDecisionsRepo) Projects(ctx context.Context, userID int64) (*domain.ProjectIndex, error) {
	return loadOwnerProjects(ctx, QuerierFromContext(ctx, r.pool), userID)
}

// memoryDecisionsSQL lists answered cards and decision lines of the register
// in the threads the viewer ($1 user, $2 agent) could read: its own, its
// teams' and those one of its agents is in. The source still checks each one.
// memoryDecisionsQuery completes its placeholders and filters.
const memoryDecisionsSQL = `
	SELECT c.source, c.id, c.thread_id, c.at, c.message_id, c.question, c.options,
	       c.answer_options, c.answer_text, c.answered_by_type, c.said_by_human, c.auto_status,
	       c.content_key_id,
	       t.scope, COALESCE(t.owner_user_id, 0),
	       s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
	       COALESCE(spa.repo, ''), COALESCE(spa.machine_id, 0), COALESCE(spm.owner_user_id, 0)
	FROM (
	    SELECT 'card'::text AS source, m.id, m.thread_id, m.answered_at AS at, m.id AS message_id,
	           m.content AS question, m.options, m.answer_options, m.answer_text,
	           COALESCE(ab.agent_type, '') AS answered_by_type, FALSE AS said_by_human,
	           m.author_session AS session_id,
	           COALESCE((SELECT aa.status FROM auto_answers aa WHERE aa.message_id = m.id), '') AS auto_status,
	           m.content_key_id
	    FROM messages m
	    LEFT JOIN agents ab ON ab.id = m.answered_by
	    WHERE m.kind = 'request' AND m.answered_at IS NOT NULL AND m.withdrawn_at IS NULL
	      AND m.deleted_at IS NULL AND m.archived_at IS NULL{card_match}
	    UNION ALL
	    SELECT 'register', d.id, d.thread_id, d.created_at, COALESCE(d.message_id, 0),
	           d.text, NULL, NULL, NULL, '', d.said_by_human, d.session_id, '',
	           d.content_key_id
	    FROM decisions d
	    WHERE d.kind = 'decision'{register_match}
	) c
	JOIN threads t ON t.id = c.thread_id
	LEFT JOIN sessions s ON s.id = c.session_id
	LEFT JOIN agents spa ON spa.id = s.agent_id
	LEFT JOIN machines spm ON spm.id = spa.machine_id
	WHERE (t.owner_user_id = $1
	       OR t.team_id IN (SELECT team_id FROM team_members WHERE user_id = $1)
	       OR EXISTS (
	           SELECT 1 FROM thread_participants p
	           JOIN agents pa ON pa.id = p.agent_id
	           LEFT JOIN machines pm ON pm.id = pa.machine_id
	           WHERE p.thread_id = t.id AND (pa.id = $2 OR pa.user_id = $1 OR pm.owner_user_id = $1)))`

// ListDecisionRecords implements memoryports.DecisionRecords.
func (r *MemoryDecisionsRepo) ListDecisionRecords(ctx context.Context, f memoryports.DecisionFilter) ([]memoryports.DecisionRecord, error) {
	query, args := memoryDecisionsQuery(f)
	plain, err := r.queryDecisionRecords(ctx, f.ViewerUserID, query, args...)
	if err != nil {
		return nil, err
	}
	if len(f.Terms) == 0 {
		return plain, nil
	}
	encrypted, err := r.listEncryptedDecisionRecords(ctx, f)
	if err != nil {
		return nil, err
	}
	return mergeDecisionRecords(plain, encrypted, f.Limit), nil
}

func (r *MemoryDecisionsRepo) queryDecisionRecords(ctx context.Context, viewerUserID int64, query string, args ...any) ([]memoryports.DecisionRecord, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list decisions for user %d: %w", viewerUserID, err)
	}
	defer rows.Close()
	var out []memoryports.DecisionRecord
	for rows.Next() {
		record, err := scanDecisionRecord(rows, r.secretKeys)
		if err != nil {
			return nil, fmt.Errorf("scan decision of user %d: %w", viewerUserID, err)
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// memoryCardTSVector is the searched text of an answered card, written as the
// expression of ix_messages_answered_card_search (000086): the two must match,
// with the conditions on the card, for the index to serve the search.
const memoryCardTSVector = "to_tsvector('agora_search', " +
	"answered_card_search_text(m.content, m.answer_text, m.options, m.answer_options))"

func memoryDecisionsQuery(f memoryports.DecisionFilter) (string, []any) {
	var q strings.Builder
	args := []any{f.ViewerUserID, f.ViewerAgentID}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	// The words are matched inside each branch, where the card index applies.
	cardMatch, registerMatch := "", ""
	if expr, termArgs := memoryTSQuerySQL(f.Terms, len(args)+1); expr != "" {
		cardMatch = " AND m.content_key_id IS NULL AND " + memoryCardTSVector + " @@ " + expr
		registerMatch = " AND d.content_key_id IS NULL AND to_tsvector('agora_search', d.text) @@ " + expr
		args = append(args, termArgs...)
	}
	q.WriteString(strings.NewReplacer("{card_match}", cardMatch, "{register_match}", registerMatch).
		Replace(memoryDecisionsSQL))
	if f.ThreadID > 0 {
		q.WriteString(" AND c.thread_id = " + arg(f.ThreadID))
	}
	if f.ExcludeThreadID > 0 {
		q.WriteString(" AND c.thread_id <> " + arg(f.ExcludeThreadID))
	}
	if f.Before != nil {
		q.WriteString(" AND date_trunc('milliseconds', c.at) <= " + arg(f.Before.At.Truncate(time.Millisecond)))
	}
	if f.After != nil {
		q.WriteString(" AND (date_trunc('milliseconds', c.at), c.id, c.source) < (" +
			arg(f.After.At.Truncate(time.Millisecond)) + "::timestamptz, " + arg(f.After.ID) + "::bigint, " +
			arg(string(f.After.Source)) + "::text)")
	}
	q.WriteString(" ORDER BY date_trunc('milliseconds', c.at) DESC, c.id DESC, c.source DESC LIMIT " + arg(f.Limit))
	return q.String(), args
}

func scanDecisionRecord(rows pgx.Rows, ring domain.SecretKeyRing) (memoryports.DecisionRecord, error) {
	var (
		rec                            memoryports.DecisionRecord
		source, question               string
		answerText, contentKeyID       *string
		answeredByType, autoStatus     string
		id, threadID, messageID        int64
		at                             time.Time
		optionsJSON, answerOptionsJSON []byte
		saidByHuman                    bool
	)
	in := &rec.Project
	if err := rows.Scan(&source, &id, &threadID, &at, &messageID, &question, &optionsJSON,
		&answerOptionsJSON, &answerText, &answeredByType, &saidByHuman, &autoStatus,
		&contentKeyID,
		&rec.ThreadScope, &rec.ThreadOwnerUserID,
		&in.RepositoryID, &in.Remote, &in.RepoRoot, &in.CWD, &in.AgentRepo, &in.MachineID, &rec.PosterUserID); err != nil {
		return memoryports.DecisionRecord{}, err
	}
	if domain.MemoryDecisionSource(source) == domain.MemoryDecisionSourceRegister {
		plainText, err := domain.ReadStoredContent(ring, domain.ThreadContentScope("decisions", "text", threadID), contentKeyID, question)
		if err != nil {
			return memoryports.DecisionRecord{}, fmt.Errorf("open decision %d: %w", id, err)
		}
		rec.RegisterMessageID = messageID
		rec.Register = &domain.MemoryRegisterEntry{
			ID: id, ThreadID: threadID, Kind: domain.DecisionKindDecision, Text: plainText,
			SaidByHuman: saidByHuman, At: at,
		}
		return rec, nil
	}
	plainQuestion, err := domain.ReadStoredContent(ring, domain.ThreadContentScope("messages", "content", threadID), contentKeyID, question)
	if err != nil {
		return memoryports.DecisionRecord{}, fmt.Errorf("open card question %d: %w", id, err)
	}
	plainAnswer, err := decryptOptionalContent(ring, domain.ThreadContentScope("messages", "answer_text", threadID), contentKeyID, answerText)
	if err != nil {
		return memoryports.DecisionRecord{}, fmt.Errorf("open card answer %d: %w", id, err)
	}
	rec.Card = &domain.MemoryCard{
		MessageID: id, ThreadID: threadID, Question: plainQuestion, AnswerText: plainAnswer,
		AnsweredAt: &at, AnsweredByHuman: domain.IsHumanAgentType(answeredByType),
		AutoAnswer: apiv3.AutoAnswerStatus(autoStatus),
	}
	if len(optionsJSON) > 0 {
		plainOptions, err := domain.ReadStoredContentJSON(ring, domain.ThreadContentScope("messages", "options", threadID), contentKeyID, optionsJSON)
		if err != nil {
			return memoryports.DecisionRecord{}, fmt.Errorf("open options of card %d: %w", id, err)
		}
		if err := json.Unmarshal(plainOptions, &rec.Card.Options); err != nil {
			return memoryports.DecisionRecord{}, fmt.Errorf("decode options of card %d: %w", id, err)
		}
	}
	rec.Card.AnswerOptions = decodeChosenOptions(answerOptionsJSON)
	return rec, nil
}

// decodeChosenOptions reads the chosen options of a card as
// answered_card_search_text does: a value that is not a list chooses nothing,
// and an element that is not a whole number is ignored.
func decodeChosenOptions(raw []byte) []int {
	var elements []json.RawMessage
	if json.Unmarshal(raw, &elements) != nil {
		return nil
	}
	var chosen []int
	for _, element := range elements {
		var index *int32
		if json.Unmarshal(element, &index) == nil && index != nil {
			chosen = append(chosen, int(*index))
		}
	}
	return chosen
}
