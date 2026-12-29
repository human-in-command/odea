package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type questionMetaRow struct {
	id            int64
	answerMode    apiv3.QuestionAnswerMode
	answeredAt    *time.Time
	answeredBy    *int64
	answerOptsRaw []byte
	answerText    *string
	automatic     bool
}

func loadQuestionAnswerStates(
	ctx context.Context,
	querier Querier,
	messageIDs []int64,
	isOperator bool,
	enc contentCrypto,
) (map[int64]*apiv3.QuestionAnswerState, error) {
	out := make(map[int64]*apiv3.QuestionAnswerState)
	ids := dedupePositiveIDs(messageIDs)
	if len(ids) == 0 {
		return out, nil
	}

	metaByID, err := queryQuestionMetaRows(ctx, querier, ids, enc)
	if err != nil {
		return nil, err
	}
	if len(metaByID) == 0 {
		return out, nil
	}

	recsByMsg, err := queryQuestionRecipientFacts(ctx, querier, enc, ids)
	if err != nil {
		return nil, err
	}

	for msgID, meta := range metaByID {
		msgOpts, _ := decodeCardInts(meta.answerOptsRaw)
		state := domain.BuildQuestionAnswerState(
			meta.answerMode,
			meta.answeredAt,
			meta.answeredBy,
			msgOpts,
			derefText(meta.answerText),
			meta.automatic,
			isOperator,
			recsByMsg[msgID],
		)
		if state != nil {
			out[msgID] = state
		}
	}
	return out, nil
}

func queryQuestionMetaRows(ctx context.Context, querier Querier, ids []int64, enc contentCrypto) (map[int64]questionMetaRow, error) {
	rows, err := querier.Query(ctx, `
		SELECT m.id, m.thread_id, m.answer_mode, m.answered_at, m.answered_by,
		       m.answer_options, m.answer_text, m.content_key_id,
		       EXISTS (
		           SELECT 1 FROM auto_answers aa
		           WHERE aa.message_id = m.id AND aa.status IN ('sent', 'corrected')
		       )
		FROM messages m
		WHERE m.id = ANY($1::bigint[])
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("query question answer metadata: %w", err)
	}
	defer rows.Close()

	metaByID := make(map[int64]questionMetaRow, len(ids))
	for rows.Next() {
		var (
			meta         questionMetaRow
			threadID     int64
			modeStr      string
			contentKeyID *string
		)
		if err := rows.Scan(
			&meta.id, &threadID, &modeStr, &meta.answeredAt, &meta.answeredBy,
			&meta.answerOptsRaw, &meta.answerText, &contentKeyID, &meta.automatic,
		); err != nil {
			return nil, fmt.Errorf("scan question answer metadata: %w", err)
		}
		if meta.answerText, err = enc.openMessageOptText(threadID, "answer_text", contentKeyID, meta.answerText); err != nil {
			return nil, err
		}
		meta.answerMode = apiv3.QuestionAnswerMode(modeStr).Effective()
		metaByID[meta.id] = meta
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate question answer metadata: %w", err)
	}
	return metaByID, nil
}

func queryQuestionRecipientFacts(ctx context.Context, querier Querier, crypto contentCrypto, ids []int64) (map[int64][]domain.QuestionRecipientFact, error) {
	rows, err := querier.Query(ctx, `
		SELECT msg.thread_id, rs.message_id, rs.agent_id, COALESCE(a.user_id, mach.owner_user_id),
		       a.name, COALESCE(NULLIF(u.display_name, ''), u.login, a.name),
		       a.agent_type, rs.done_at, rs.result,
		       rs.answer_options, rs.answer_text, rs.content_key_id, rs.answered_at, rs.left_at
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents a ON a.id = rs.agent_id
		LEFT JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, mach.owner_user_id)
		WHERE rs.message_id = ANY($1::bigint[])
		ORDER BY rs.message_id ASC, rs.id ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("query question recipient facts: %w", err)
	}
	defer rows.Close()

	byMsg := make(map[int64][]domain.QuestionRecipientFact)
	for rows.Next() {
		var (
			threadID   int64
			msgID      int64
			fact       domain.QuestionRecipientFact
			resultPtr  *string
			ansOptsRaw []byte
			ansTextPtr *string
			keyID      *string
		)
		if err := rows.Scan(
			&threadID, &msgID, &fact.AgentID, &fact.UserID,
			&fact.AgentName, &fact.DisplayName,
			&fact.AgentType, &fact.DoneAt, &resultPtr,
			&ansOptsRaw, &ansTextPtr, &keyID, &fact.AnsweredAt, &fact.LeftAt,
		); err != nil {
			return nil, fmt.Errorf("scan question recipient fact: %w", err)
		}
		if fact.Result, err = crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", threadID), keyID, resultPtr); err != nil {
			return nil, fmt.Errorf("open request status result for message %d: %w", msgID, err)
		}
		if fact.AnswerText, err = crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "answer_text", threadID), keyID, ansTextPtr); err != nil {
			return nil, fmt.Errorf("open request status answer_text for message %d: %w", msgID, err)
		}
		if opts, decodeErr := decodeCardInts(ansOptsRaw); decodeErr == nil {
			fact.AnswerOptions = opts
		}
		byMsg[msgID] = append(byMsg[msgID], fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate question recipient facts: %w", err)
	}
	return byMsg, nil
}

func (r *MessagingRepo) ListQuestionAnswerStates(ctx context.Context, msgIDs []int64, isOperator bool) (map[int64]*apiv3.QuestionAnswerState, error) {
	return loadQuestionAnswerStates(ctx, QuerierFromContext(ctx, r.pool), msgIDs, isOperator, r.crypto)
}

func (r *UIRepo) attachQuestionAnswerStates(ctx context.Context, items []uiports.UIPendingRequest) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	for idx, item := range items {
		ids[idx] = item.MessageID
	}
	states, err := loadQuestionAnswerStates(ctx, r.q(ctx), ids, true, r.crypto)
	if err != nil {
		return err
	}
	for idx := range items {
		if state := states[items[idx].MessageID]; state != nil {
			items[idx].AnswerMode = state.Mode
			items[idx].AnswerState = state
		}
	}
	return nil
}

func (r *UIRepo) appendForYouMainRequestRecipient(row forYouMainScanRow, byMsg map[int64][]domain.QuestionRecipientFact) error {
	result, err := r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "result", row.id3), row.tk1, row.s4)
	if err != nil {
		return fmt.Errorf("open request status result for message %d: %w", row.id1, err)
	}
	answerText, err := r.crypto.readOptionalContentText(domain.ThreadContentScope("request_statuses", "answer_text", row.id3), row.tk1, row.s5)
	if err != nil {
		return fmt.Errorf("open request status answer_text for message %d: %w", row.id1, err)
	}
	fact := domain.QuestionRecipientFact{
		AgentID:     row.id2,
		UserID:      row.opt1,
		AgentName:   derefText(row.s1),
		DisplayName: derefText(row.s2),
		AgentType:   derefText(row.s3),
		DoneAt:      row.ts1,
		Result:      result,
		AnswerText:  answerText,
		AnsweredAt:  row.ts2,
		LeftAt:      row.ts3,
	}
	if opts, err := decodeCardInts(row.j1); err == nil {
		fact.AnswerOptions = opts
	}
	byMsg[row.id1] = append(byMsg[row.id1], fact)
	return nil
}

func applyForYouQuestionAnswerStates(
	items []uiports.UIPendingRequest,
	answeredAtByMsg map[int64]*time.Time,
	recipientsByMsg map[int64][]domain.QuestionRecipientFact,
) {
	for idx := range items {
		item := &items[idx]
		answerState := domain.BuildQuestionAnswerState(
			item.AnswerMode,
			answeredAtByMsg[item.MessageID],
			nil,
			nil,
			"",
			false,
			true,
			recipientsByMsg[item.MessageID],
		)
		if answerState != nil {
			item.AnswerMode = answerState.Mode
			item.AnswerState = answerState
		}
	}
}

func (r *OrchestrationRepo) attachDeliveryAnswerProgress(ctx context.Context, querier Querier, items []domain.DeliveryItem) error {
	var parentIDs []int64
	for _, item := range items {
		if item.Kind == "message" && item.ReplyTo > 0 && item.AnsweredRequest {
			parentIDs = append(parentIDs, item.ReplyTo)
		}
	}
	if len(parentIDs) == 0 {
		return nil
	}
	states, err := loadQuestionAnswerStates(ctx, querier, parentIDs, false, r.crypto)
	if err != nil {
		return err
	}
	for idx := range items {
		if items[idx].Kind == "message" && items[idx].ReplyTo > 0 && items[idx].AnsweredRequest {
			items[idx].AnswerProgress = domain.BuildDeliveryAnswerProgress(states[items[idx].ReplyTo])
		}
	}
	return nil
}
