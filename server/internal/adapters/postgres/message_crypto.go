package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type messageContentInput struct {
	threadID        int64
	ownerUserID     *int64
	teamID          *int64
	kind            string
	content         string
	summary         *string
	options         []byte
	evidence        []byte
	eventData       []byte
	answerText      *string
	answerOptions   []byte
	withdrawnReason *string
	deletedReason   *string
	forceEncrypt    bool
	skipSearchMarks bool
}

type sealedMessageRow struct {
	content         string
	summary         *string
	options         []byte
	evidence        []byte
	eventData       []byte
	answerText      *string
	withdrawnReason *string
	deletedReason   *string
	contentKeyID    *string
	searchMarks     []int64
}

type storedMessageContentRow struct {
	threadID        int64
	ownerUserID     *int64
	teamID          *int64
	kind            string
	event           string
	contentKeyID    *string
	content         string
	summary         *string
	options         []byte
	evidence        []byte
	eventData       []byte
	answerText      *string
	answerOptions   []byte
	withdrawnReason *string
	deletedReason   *string
}

func messageEventDataClearKeys() []string {
	col, ok := domain.LookupStoredTextColumn("messages", "event_data")
	if !ok {
		return nil
	}
	return col.ClearKeys
}

func messageSearchMarkScope(ownerUserID, teamID *int64) (domain.SearchMarkScope, bool) {
	if ownerUserID != nil && *ownerUserID > 0 {
		return domain.OwnerSearchMarkScope(*ownerUserID), true
	}
	if teamID != nil && *teamID > 0 {
		return domain.TeamSearchMarkScope(*teamID), true
	}
	return domain.SearchMarkScope{}, false
}

func nilIfEmptyBytes(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

func (c contentCrypto) effectiveMode(existingKeyID *string, forceEncrypt bool) domain.ContentEncryptionMode {
	if forceEncrypt || existingKeyID != nil {
		return domain.ContentEncryptionOn
	}
	return c.mode
}

func (c contentCrypto) sealMessageFields(input messageContentInput) (sealedMessageRow, error) {
	mode := c.effectiveMode(nil, input.forceEncrypt)
	if mode == "" || mode == domain.ContentEncryptionOff {
		return sealedMessageRow{
			content:         input.content,
			summary:         input.summary,
			options:         nilIfEmptyBytes(input.options),
			evidence:        nilIfEmptyBytes(input.evidence),
			eventData:       nilIfEmptyBytes(input.eventData),
			answerText:      input.answerText,
			withdrawnReason: input.withdrawnReason,
			deletedReason:   input.deletedReason,
		}, nil
	}
	if mode != domain.ContentEncryptionOn {
		return sealedMessageRow{}, fmt.Errorf("unsupported content encryption mode %q: %w", mode, domain.ErrInvalidInput)
	}

	var out sealedMessageRow
	sealedContent, keyID, err := domain.WriteStoredContent(mode, c.ring, domain.ThreadContentScope("messages", "content", input.threadID), input.content)
	if err != nil {
		return sealedMessageRow{}, fmt.Errorf("seal message content in thread %d: %w", input.threadID, err)
	}
	out.content = sealedContent
	out.contentKeyID = keyID

	if out.summary, err = c.sealOptMessageText(mode, input.threadID, "summary", input.summary); err != nil {
		return sealedMessageRow{}, err
	}
	if out.answerText, err = c.sealOptMessageText(mode, input.threadID, "answer_text", input.answerText); err != nil {
		return sealedMessageRow{}, err
	}
	if out.withdrawnReason, err = c.sealOptMessageText(mode, input.threadID, "withdrawn_reason", input.withdrawnReason); err != nil {
		return sealedMessageRow{}, err
	}
	if out.deletedReason, err = c.sealOptMessageText(mode, input.threadID, "deleted_reason", input.deletedReason); err != nil {
		return sealedMessageRow{}, err
	}
	if out.options, err = c.sealOptMessageJSON(mode, input.threadID, "options", input.options); err != nil {
		return sealedMessageRow{}, err
	}
	if out.evidence, err = c.sealOptMessageJSON(mode, input.threadID, "evidence", input.evidence); err != nil {
		return sealedMessageRow{}, err
	}
	if len(input.eventData) > 0 {
		sealedEvt, _, err := domain.WriteStoredContentJSONWithClearKeys(
			mode, c.ring, domain.ThreadContentScope("messages", "event_data", input.threadID),
			input.eventData, messageEventDataClearKeys(),
		)
		if err != nil {
			return sealedMessageRow{}, fmt.Errorf("seal message event_data in thread %d: %w", input.threadID, err)
		}
		out.eventData = sealedEvt
	}

	if !input.skipSearchMarks && input.deletedReason == nil {
		marks, err := c.computeMessageSearchMarks(input)
		if err != nil {
			return sealedMessageRow{}, fmt.Errorf("compute search marks in thread %d: %w", input.threadID, err)
		}
		out.searchMarks = marks
	}
	return out, nil
}

func (c contentCrypto) sealOptMessageText(mode domain.ContentEncryptionMode, threadID int64, column string, plain *string) (*string, error) {
	if plain == nil {
		return nil, nil
	}
	sealed, _, err := domain.WriteStoredContent(mode, c.ring, domain.ThreadContentScope("messages", column, threadID), *plain)
	if err != nil {
		return nil, fmt.Errorf("seal message %s in thread %d: %w", column, threadID, err)
	}
	return &sealed, nil
}

func (c contentCrypto) sealOptMessageJSON(mode domain.ContentEncryptionMode, threadID int64, column string, plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	sealed, _, err := domain.WriteStoredContentJSON(mode, c.ring, domain.ThreadContentScope("messages", column, threadID), plain)
	if err != nil {
		return nil, fmt.Errorf("seal message %s in thread %d: %w", column, threadID, err)
	}
	return sealed, nil
}

func (c contentCrypto) computeMessageSearchMarks(input messageContentInput) ([]int64, error) {
	if input.kind == domain.MessageKindSystem {
		return nil, nil
	}
	scope, ok := messageSearchMarkScope(input.ownerUserID, input.teamID)
	if !ok {
		return nil, nil
	}
	texts := make([]string, 0, 3)
	if input.content != "" {
		texts = append(texts, input.content)
	}
	if input.summary != nil && *input.summary != "" {
		texts = append(texts, *input.summary)
	}
	if input.kind == domain.MessageKindRequest && (input.answerText != nil || len(input.answerOptions) > 0) {
		var opts []string
		if len(input.options) > 0 {
			_ = json.Unmarshal(input.options, &opts)
		}
		cardText := domain.AnsweredCardSearchText(input.content, derefText(input.answerText), opts, decodeChosenOptions(input.answerOptions))
		if cardText != "" {
			texts = append(texts, cardText)
		}
	}
	if len(texts) == 0 {
		return nil, nil
	}
	return domain.SearchMarks(c.ring, scope, texts...)
}

func (c contentCrypto) sealSystemMessage(threadID int64, content string, eventData []byte, forceEncrypt bool) (string, []byte, *string, error) {
	sealed, err := c.sealMessageFields(messageContentInput{
		threadID:        threadID,
		kind:            domain.MessageKindSystem,
		content:         content,
		eventData:       eventData,
		forceEncrypt:    forceEncrypt,
		skipSearchMarks: true,
	})
	if err != nil {
		return "", nil, nil, err
	}
	return sealed.content, sealed.eventData, sealed.contentKeyID, nil
}

func (c contentCrypto) sealErasedMessage(threadID int64, reason string) (string, string, *string, error) {
	sealed, err := c.sealMessageFields(messageContentInput{
		threadID:        threadID,
		kind:            domain.MessageKindMessage,
		content:         "",
		deletedReason:   &reason,
		skipSearchMarks: true,
	})
	if err != nil {
		return "", "", nil, err
	}
	return sealed.content, derefText(sealed.deletedReason), sealed.contentKeyID, nil
}

func (c contentCrypto) openMessageText(threadID int64, column string, keyID *string, stored string) (string, error) {
	plain, err := domain.ReadStoredContent(c.ring, domain.ThreadContentScope("messages", column, threadID), keyID, stored)
	if err != nil {
		return "", fmt.Errorf("open message %s in thread %d: %w", column, threadID, err)
	}
	return plain, nil
}

func (c contentCrypto) openMessageOptText(threadID int64, column string, keyID, stored *string) (*string, error) {
	if stored == nil {
		return nil, nil
	}
	plain, err := c.openMessageText(threadID, column, keyID, *stored)
	if err != nil {
		return nil, err
	}
	return &plain, nil
}

func (c contentCrypto) openMessageOptString(threadID int64, column string, keyID, stored *string) (string, error) {
	if stored == nil {
		return "", nil
	}
	return c.openMessageText(threadID, column, keyID, *stored)
}

func (c contentCrypto) openMessageJSON(threadID int64, column string, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSON(c.ring, domain.ThreadContentScope("messages", column, threadID), keyID, stored)
	if err != nil {
		return nil, fmt.Errorf("open message %s in thread %d: %w", column, threadID, err)
	}
	return plain, nil
}

func (c contentCrypto) openMessageEventData(threadID int64, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSONWithClearKeys(c.ring, domain.ThreadContentScope("messages", "event_data", threadID), keyID, stored)
	if err != nil {
		return nil, fmt.Errorf("open message event_data in thread %d: %w", threadID, err)
	}
	return plain, nil
}

func (c contentCrypto) lockStoredMessageContentRow(ctx context.Context, querier Querier, whereSQL string, args ...any) (storedMessageContentRow, bool, error) {
	var row storedMessageContentRow
	err := querier.QueryRow(ctx, `
		SELECT thread_id, owner_user_id, team_id, kind, COALESCE(event, ''), content_key_id,
		       content, summary, options, evidence, event_data,
		       answer_text, answer_options, withdrawn_reason, deleted_reason
		FROM messages
		WHERE `+whereSQL+`
		FOR UPDATE
	`, args...).Scan(
		&row.threadID, &row.ownerUserID, &row.teamID, &row.kind, &row.event, &row.contentKeyID,
		&row.content, &row.summary, &row.options, &row.evidence, &row.eventData,
		&row.answerText, &row.answerOptions, &row.withdrawnReason, &row.deletedReason,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedMessageContentRow{}, false, nil
	}
	if err != nil {
		return storedMessageContentRow{}, false, err
	}
	return row, true, nil
}

func (c contentCrypto) openStoredMessageContentRow(row storedMessageContentRow) (messageContentInput, error) {
	plain := messageContentInput{
		threadID:      row.threadID,
		ownerUserID:   row.ownerUserID,
		teamID:        row.teamID,
		kind:          row.kind,
		answerOptions: row.answerOptions,
	}
	var err error
	if plain.content, err = c.openMessageText(row.threadID, "content", row.contentKeyID, row.content); err != nil {
		return messageContentInput{}, err
	}
	if plain.summary, err = c.openMessageOptText(row.threadID, "summary", row.contentKeyID, row.summary); err != nil {
		return messageContentInput{}, err
	}
	if plain.options, err = c.openMessageJSON(row.threadID, "options", row.contentKeyID, row.options); err != nil {
		return messageContentInput{}, err
	}
	if plain.evidence, err = c.openMessageJSON(row.threadID, "evidence", row.contentKeyID, row.evidence); err != nil {
		return messageContentInput{}, err
	}
	if plain.eventData, err = c.openMessageEventData(row.threadID, row.contentKeyID, row.eventData); err != nil {
		return messageContentInput{}, err
	}
	if plain.answerText, err = c.openMessageOptText(row.threadID, "answer_text", row.contentKeyID, row.answerText); err != nil {
		return messageContentInput{}, err
	}
	if plain.withdrawnReason, err = c.openMessageOptText(row.threadID, "withdrawn_reason", row.contentKeyID, row.withdrawnReason); err != nil {
		return messageContentInput{}, err
	}
	if plain.deletedReason, err = c.openMessageOptText(row.threadID, "deleted_reason", row.contentKeyID, row.deletedReason); err != nil {
		return messageContentInput{}, err
	}
	return plain, nil
}

func (c contentCrypto) rewriteStoredMessageContent(
	ctx context.Context,
	querier Querier,
	messageID int64,
	row storedMessageContentRow,
	plain messageContentInput,
) (sealedMessageRow, error) {
	plain.forceEncrypt = row.contentKeyID != nil
	silent := domain.IsSilentSystemMessage(row.kind, row.event, plain.eventData)
	sealed, err := c.sealMessageFields(plain)
	if err != nil {
		return sealedMessageRow{}, err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE messages
		SET content = $2,
		    summary = $3,
		    options = $4,
		    evidence = $5,
		    event_data = $6,
		    answer_text = $7,
		    withdrawn_reason = $8,
		    deleted_reason = $9,
		    content_key_id = $10,
		    search_marks = $11,
		    silent = $12
		WHERE id = $1
	`, messageID, sealed.content, sealed.summary, sealed.options, sealed.evidence,
		sealed.eventData, sealed.answerText, sealed.withdrawnReason, sealed.deletedReason,
		sealed.contentKeyID, sealed.searchMarks, silent); err != nil {
		return sealedMessageRow{}, fmt.Errorf("rewrite message %d encrypted content: %w", messageID, err)
	}
	return sealed, nil
}

func (c contentCrypto) markMessageAnswered(
	ctx context.Context,
	querier Querier,
	messageID int64,
	optsJSON []byte,
	answerText *string,
	answeredBy int64,
	now time.Time,
) error {
	row, found, err := c.lockStoredMessageContentRow(ctx, querier,
		`id = $1 AND answered_at IS NULL AND withdrawn_at IS NULL`, messageID)
	if err != nil {
		return fmt.Errorf("lock answered message %d: %w", messageID, err)
	}
	if !found {
		return nil
	}
	if row.contentKeyID == nil && c.mode != domain.ContentEncryptionOn {
		if _, err := querier.Exec(ctx, `
			UPDATE messages
			SET answer_options = $1, answer_text = $2, answered_at = $3, answered_by = $4
			WHERE id = $5 AND answered_at IS NULL AND withdrawn_at IS NULL
		`, optsJSON, answerText, now, answeredBy, messageID); err != nil {
			return fmt.Errorf("update answered message %d: %w", messageID, err)
		}
		return nil
	}
	plain, err := c.openStoredMessageContentRow(row)
	if err != nil {
		return fmt.Errorf("open answered message %d: %w", messageID, err)
	}
	plain.answerText = answerText
	plain.answerOptions = optsJSON
	if _, err := c.rewriteStoredMessageContent(ctx, querier, messageID, row, plain); err != nil {
		return fmt.Errorf("update answered message %d: %w", messageID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE messages
		SET answer_options = $1, answered_at = $2, answered_by = $3
		WHERE id = $4 AND answered_at IS NULL AND withdrawn_at IS NULL
	`, optsJSON, now, answeredBy, messageID); err != nil {
		return fmt.Errorf("mark message %d answered: %w", messageID, err)
	}
	return nil
}

func (c contentCrypto) markMessageWithdrawn(
	ctx context.Context,
	querier Querier,
	messageID, byAgentID int64,
	reason string,
	now time.Time,
	requireUnanswered bool,
) (bool, error) {
	whereSQL := `id = $1 AND kind = 'request' AND withdrawn_at IS NULL AND deleted_at IS NULL`
	if requireUnanswered {
		whereSQL += ` AND answered_at IS NULL`
	}
	row, found, err := c.lockStoredMessageContentRow(ctx, querier, whereSQL, messageID)
	if err != nil {
		return false, fmt.Errorf("lock request %d for withdraw: %w", messageID, err)
	}
	if !found {
		return false, nil
	}
	if row.contentKeyID == nil && c.mode != domain.ContentEncryptionOn {
		if _, err := querier.Exec(ctx, `
			UPDATE messages
			SET withdrawn_at = $2, withdrawn_by = $3, withdrawn_reason = $4
			WHERE id = $1
		`, messageID, now, byAgentID, reason); err != nil {
			return false, fmt.Errorf("withdraw request %d: %w", messageID, err)
		}
		return true, nil
	}
	plain, err := c.openStoredMessageContentRow(row)
	if err != nil {
		return false, fmt.Errorf("open request %d for withdraw: %w", messageID, err)
	}
	plain.withdrawnReason = &reason
	if _, err := c.rewriteStoredMessageContent(ctx, querier, messageID, row, plain); err != nil {
		return false, fmt.Errorf("withdraw request %d: %w", messageID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE messages
		SET withdrawn_at = $2, withdrawn_by = $3
		WHERE id = $1
	`, messageID, now, byAgentID); err != nil {
		return false, fmt.Errorf("mark request %d withdrawn: %w", messageID, err)
	}
	return true, nil
}

func hasJSONObjectKey(raw []byte, key string) bool {
	if len(raw) == 0 {
		return false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	_, ok := obj[key]
	return ok
}
