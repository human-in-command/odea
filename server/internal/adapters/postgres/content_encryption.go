package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type contentCrypto struct {
	mode domain.ContentEncryptionMode
	ring domain.SecretKeyRing
}

func (c *contentCrypto) configure(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) {
	c.mode = mode
	c.ring = ring
}

func (c contentCrypto) readContentText(scope domain.ContentScope, keyID *string, stored string) (string, error) {
	if domain.ContentStorageFormOf(keyID) == domain.ContentFormPlain {
		return stored, nil
	}
	return domain.ReadStoredContent(c.ring, scope, keyID, stored)
}

func (c contentCrypto) readOptionalContentText(scope domain.ContentScope, keyID, stored *string) (string, error) {
	if stored == nil {
		return "", nil
	}
	return c.readContentText(scope, keyID, *stored)
}

func (c contentCrypto) readOptionalContentTextPtr(scope domain.ContentScope, keyID, stored *string) (*string, error) {
	if stored == nil {
		return nil, nil
	}
	plain, err := c.readContentText(scope, keyID, *stored)
	if err != nil {
		return nil, err
	}
	return &plain, nil
}

func (c contentCrypto) sealContentText(scope domain.ContentScope, plain string) (string, *string, error) {
	return domain.WriteStoredContent(c.mode, c.ring, scope, plain)
}

func (c contentCrypto) sealOptionalContentTextPtr(scope domain.ContentScope, plain *string) (*string, *string, error) {
	if plain == nil {
		return nil, nil, nil
	}
	if c.mode != domain.ContentEncryptionOn {
		return plain, nil, nil
	}
	sealed, keyID, err := domain.WriteStoredContent(c.mode, c.ring, scope, *plain)
	if err != nil {
		return nil, nil, err
	}
	return &sealed, keyID, nil
}

func (c contentCrypto) readThreadText(threadID int64, column string, keyID *string, stored string) (string, error) {
	return c.readContentText(domain.ThreadContentScope("threads", column, threadID), keyID, stored)
}

func (c contentCrypto) readOptionalThreadText(threadID int64, column string, keyID, stored *string) (string, error) {
	return c.readOptionalContentText(domain.ThreadContentScope("threads", column, threadID), keyID, stored)
}

func (c contentCrypto) readOptionalThreadTextPtr(threadID int64, column string, keyID, stored *string) (*string, error) {
	return c.readOptionalContentTextPtr(domain.ThreadContentScope("threads", column, threadID), keyID, stored)
}

type sealedThreadFields struct {
	subject     string
	goal        *string
	conclusion  *string
	humanQuote  *string
	keyID       *string
	searchMarks []int64
}

func (c contentCrypto) sealThreadFields(
	threadID int64,
	ownerUserID, teamID *int64,
	subject string,
	goal, conclusion, humanQuote *string,
) (sealedThreadFields, error) {
	out := sealedThreadFields{
		subject:    subject,
		goal:       normalizeOptionalNonEmpty(goal),
		conclusion: normalizeOptionalNonEmpty(conclusion),
		humanQuote: normalizeOptionalNonEmpty(humanQuote),
	}
	if c.mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedSubject, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("threads", "subject", threadID), subject)
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("seal thread %d subject: %w", threadID, err)
	}
	out.subject = sealedSubject
	out.keyID = keyID

	if out.goal, err = c.sealOptionalThreadText(threadID, "goal", out.goal); err != nil {
		return sealedThreadFields{}, err
	}
	if out.conclusion, err = c.sealOptionalThreadText(threadID, "conclusion", out.conclusion); err != nil {
		return sealedThreadFields{}, err
	}
	if out.humanQuote, err = c.sealOptionalThreadText(threadID, "human_quote", out.humanQuote); err != nil {
		return sealedThreadFields{}, err
	}

	markScope, err := threadSearchMarkScope(ownerUserID, teamID)
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("thread %d search mark scope: %w", threadID, err)
	}
	marks, err := domain.SearchMarks(c.ring, markScope, subject, derefText(goal), derefText(conclusion))
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("compute thread %d search marks: %w", threadID, err)
	}
	out.searchMarks = marks
	return out, nil
}

func (c contentCrypto) sealOptionalThreadText(threadID int64, column string, plain *string) (*string, error) {
	if plain == nil || *plain == "" {
		return nil, nil
	}
	sealed, _, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("threads", column, threadID), *plain)
	if err != nil {
		return nil, fmt.Errorf("seal thread %d %s: %w", threadID, column, err)
	}
	return &sealed, nil
}

func threadSearchMarkScope(ownerUserID, teamID *int64) (domain.SearchMarkScope, error) {
	if ownerUserID != nil && *ownerUserID > 0 {
		return domain.OwnerSearchMarkScope(*ownerUserID), nil
	}
	if teamID != nil && *teamID > 0 {
		return domain.TeamSearchMarkScope(*teamID), nil
	}
	return domain.SearchMarkScope{}, fmt.Errorf("missing owner_user_id and team_id: %w", domain.ErrInvalidInput)
}

func nextThreadID(ctx context.Context, querier Querier) (int64, error) {
	var id int64
	if err := querier.QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('threads', 'id'))`).Scan(&id); err != nil {
		return 0, fmt.Errorf("allocate thread id: %w", err)
	}
	return id, nil
}

type threadContentRow struct {
	state       string
	subject     string
	goal        *string
	conclusion  *string
	humanQuote  *string
	ownerUserID *int64
	teamID      *int64
}

func (c contentCrypto) loadThreadContentForUpdate(ctx context.Context, querier Querier, threadID int64) (threadContentRow, error) {
	var (
		row        threadContentRow
		storedSubj string
		storedGoal *string
		storedConc *string
		storedQuot *string
		keyID      *string
	)
	err := querier.QueryRow(ctx, `
		SELECT state, subject, goal, conclusion, human_quote, content_key_id, owner_user_id, team_id
		FROM threads
		WHERE id = $1
		FOR UPDATE
	`, threadID).Scan(&row.state, &storedSubj, &storedGoal, &storedConc, &storedQuot, &keyID, &row.ownerUserID, &row.teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return threadContentRow{}, domain.ErrNotFound
		}
		return threadContentRow{}, fmt.Errorf("load thread %d content: %w", threadID, err)
	}
	if row.subject, err = c.readThreadText(threadID, "subject", keyID, storedSubj); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d subject: %w", threadID, err)
	}
	if row.goal, err = c.readOptionalThreadTextPtr(threadID, "goal", keyID, storedGoal); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d goal: %w", threadID, err)
	}
	if row.conclusion, err = c.readOptionalThreadTextPtr(threadID, "conclusion", keyID, storedConc); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d conclusion: %w", threadID, err)
	}
	if row.humanQuote, err = c.readOptionalThreadTextPtr(threadID, "human_quote", keyID, storedQuot); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d human_quote: %w", threadID, err)
	}
	return row, nil
}

func nonEmptyStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func normalizeOptionalNonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	copyValue := *value
	return &copyValue
}

type sealedDecisionFields struct {
	text        string
	keyID       *string
	searchMarks []int64
}

func (c contentCrypto) sealDecisionFields(threadID int64, ownerUserID, teamID *int64, plainText string) (sealedDecisionFields, error) {
	out := sealedDecisionFields{text: plainText}
	if c.mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedText, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("decisions", "text", threadID), plainText)
	if err != nil {
		return sealedDecisionFields{}, fmt.Errorf("seal decision text for thread %d: %w", threadID, err)
	}
	markScope, err := threadSearchMarkScope(ownerUserID, teamID)
	if err != nil {
		return sealedDecisionFields{}, fmt.Errorf("decision thread %d search mark scope: %w", threadID, err)
	}
	marks, err := domain.SearchMarks(c.ring, markScope, plainText)
	if err != nil {
		return sealedDecisionFields{}, fmt.Errorf("compute decision search marks for thread %d: %w", threadID, err)
	}
	out.text = sealedText
	out.keyID = keyID
	out.searchMarks = marks
	return out, nil
}

func (c contentCrypto) sealDecisionForThread(ctx context.Context, querier Querier, threadID int64, plainText string) (sealedDecisionFields, error) {
	if c.mode != domain.ContentEncryptionOn {
		return sealedDecisionFields{text: plainText}, nil
	}
	var ownerUserID, teamID *int64
	if err := querier.QueryRow(ctx, `SELECT owner_user_id, team_id FROM threads WHERE id = $1`, threadID).Scan(&ownerUserID, &teamID); err != nil {
		return sealedDecisionFields{}, fmt.Errorf("load thread %d scope for decision: %w", threadID, err)
	}
	return c.sealDecisionFields(threadID, ownerUserID, teamID, plainText)
}

type sealedRequestStatusFields struct {
	result     *string
	answerText *string
	keyID      *string
}

func (c contentCrypto) sealRequestStatusFields(threadID int64, result, answerText *string) (sealedRequestStatusFields, error) {
	out := sealedRequestStatusFields{
		result:     result,
		answerText: answerText,
	}
	if c.mode != domain.ContentEncryptionOn || (result == nil && answerText == nil) {
		return out, nil
	}
	if result != nil {
		sealed, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("request_statuses", "result", threadID), *result)
		if err != nil {
			return sealedRequestStatusFields{}, fmt.Errorf("seal request status result for thread %d: %w", threadID, err)
		}
		out.result = &sealed
		out.keyID = keyID
	}
	if answerText != nil {
		sealed, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("request_statuses", "answer_text", threadID), *answerText)
		if err != nil {
			return sealedRequestStatusFields{}, fmt.Errorf("seal request status answer_text for thread %d: %w", threadID, err)
		}
		out.answerText = &sealed
		if out.keyID == nil {
			out.keyID = keyID
		}
	}
	return out, nil
}

func breadcrumbLineScope(threadID *int64, ownerUserID int64) (domain.ContentScope, error) {
	if threadID != nil && *threadID > 0 {
		return domain.ThreadContentScope("breadcrumbs", "line", *threadID), nil
	}
	if ownerUserID <= 0 {
		return domain.ContentScope{}, fmt.Errorf("missing breadcrumb owner user id: %w", domain.ErrInvalidInput)
	}
	return domain.OwnerContentScope("breadcrumbs", "line", ownerUserID), nil
}

func loadAgentOwnerUserID(ctx context.Context, querier Querier, agentID int64) (int64, error) {
	var ownerUserID int64
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(a.user_id, m.owner_user_id, 0)
		FROM agents a
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE a.id = $1
	`, agentID).Scan(&ownerUserID); err != nil {
		return 0, fmt.Errorf("load owner user of agent %d: %w", agentID, err)
	}
	return ownerUserID, nil
}

func (c contentCrypto) sealBreadcrumbLine(ctx context.Context, querier Querier, toAgent int64, threadID *int64, plainLine string) (string, *string, error) {
	if c.mode != domain.ContentEncryptionOn {
		return plainLine, nil, nil
	}
	var ownerUserID int64
	if threadID == nil || *threadID <= 0 {
		var err error
		ownerUserID, err = loadAgentOwnerUserID(ctx, querier, toAgent)
		if err != nil {
			return "", nil, err
		}
	}
	scope, err := breadcrumbLineScope(threadID, ownerUserID)
	if err != nil {
		return "", nil, err
	}
	return domain.WriteStoredContent(c.mode, c.ring, scope, plainLine)
}

func (c contentCrypto) readBreadcrumbLine(threadID *int64, ownerUserID int64, keyID *string, stored string) (string, error) {
	if domain.ContentStorageFormOf(keyID) == domain.ContentFormPlain {
		return stored, nil
	}
	scope, err := breadcrumbLineScope(threadID, ownerUserID)
	if err != nil {
		return "", err
	}
	return domain.ReadStoredContent(c.ring, scope, keyID, stored)
}

type sealedWakeupFields struct {
	body      string
	endReason *string
	keyID     *string
}

func (c contentCrypto) sealWakeupFields(threadID int64, body string, endReason *string) (sealedWakeupFields, error) {
	out := sealedWakeupFields{
		body:      body,
		endReason: endReason,
	}
	if c.mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedBody, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("wakeups", "body", threadID), body)
	if err != nil {
		return sealedWakeupFields{}, fmt.Errorf("seal wakeup body for thread %d: %w", threadID, err)
	}
	out.body = sealedBody
	out.keyID = keyID
	if endReason != nil {
		sealedReason, _, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("wakeups", "end_reason", threadID), *endReason)
		if err != nil {
			return sealedWakeupFields{}, fmt.Errorf("seal wakeup end_reason for thread %d: %w", threadID, err)
		}
		out.endReason = &sealedReason
	}
	return out, nil
}

type lockedWakeupRow struct {
	id       int64
	threadID int64
	number   int
	body     string
}

func (c contentCrypto) loadWakeupForUpdateByID(ctx context.Context, querier Querier, wakeupID int64) (lockedWakeupRow, bool, error) {
	var (
		row        lockedWakeupRow
		storedBody string
		keyID      *string
	)
	err := querier.QueryRow(ctx, `
		SELECT id, thread_id, number, body, content_key_id
		FROM wakeups
		WHERE id = $1 AND state = 'active'
		FOR UPDATE
	`, wakeupID).Scan(&row.id, &row.threadID, &row.number, &storedBody, &keyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return lockedWakeupRow{}, false, nil
		}
		return lockedWakeupRow{}, false, fmt.Errorf("lock wakeup %d: %w", wakeupID, err)
	}
	row.body, err = c.readContentText(domain.ThreadContentScope("wakeups", "body", row.threadID), keyID, storedBody)
	if err != nil {
		return lockedWakeupRow{}, false, fmt.Errorf("open wakeup %d body: %w", wakeupID, err)
	}
	return row, true, nil
}

func (c contentCrypto) loadActiveThreadWakeupsForUpdate(ctx context.Context, querier Querier, threadID int64) ([]lockedWakeupRow, error) {
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, number, body, content_key_id
		FROM wakeups
		WHERE thread_id = $1 AND state = 'active'
		ORDER BY number ASC
		FOR UPDATE
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("lock active wakeups for thread %d: %w", threadID, err)
	}
	defer rows.Close()
	var list []lockedWakeupRow
	for rows.Next() {
		var (
			row        lockedWakeupRow
			storedBody string
			keyID      *string
		)
		if err := rows.Scan(&row.id, &row.threadID, &row.number, &storedBody, &keyID); err != nil {
			return nil, fmt.Errorf("scan locked wakeup for thread %d: %w", threadID, err)
		}
		row.body, err = c.readContentText(domain.ThreadContentScope("wakeups", "body", row.threadID), keyID, storedBody)
		if err != nil {
			return nil, fmt.Errorf("open wakeup %d body: %w", row.id, err)
		}
		list = append(list, row)
	}
	return list, rows.Err()
}
