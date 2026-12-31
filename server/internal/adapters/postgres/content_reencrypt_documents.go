package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func reencryptDocumentsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, title, content, content_key_id
		FROM documents
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock documents batch: %w", err)
	}
	type docRow struct {
		id       int64
		threadID int64
		title    string
		content  string
		keyID    *string
	}
	var items []docRow
	for rows.Next() {
		var item docRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.title, &item.content, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan documents batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate documents batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainTitle, err1 := crypto.openText("documents", "title", item.threadID, item.keyID, item.title)
		plainBody, err2 := crypto.openText("documents", "content", item.threadID, item.keyID, item.content)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealedTitle, key1, err1 := crypto.sealText("documents", "title", item.threadID, plainTitle)
		sealedBody, key2, err2 := crypto.sealText("documents", "content", item.threadID, plainBody)
		if err1 != nil || err2 != nil {
			return res, fmt.Errorf("seal document %d: %w", item.id, firstNonNilErr(err1, err2))
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE documents SET title = $2, content = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealedTitle, sealedBody, firstKeyID(key1, key2)); execErr != nil {
			return res, fmt.Errorf("update document %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func reencryptDecksBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := deckContentFilterSQL(target, ring, actionableOnly)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, title, question, choice, choice_legacy, content_key_id, search_marks IS NOT NULL
		FROM decks
		WHERE id > $1`+filterSQL+`
		ORDER BY id ASC
		LIMIT $2
		FOR UPDATE
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock decks batch: %w", err)
	}
	type deckRow struct {
		id           int64
		threadID     int64
		title        string
		question     *string
		choice       []byte
		choiceLegacy []byte
		keyID        *string
		marked       bool
	}
	var items []deckRow
	for rows.Next() {
		var item deckRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.title, &item.question, &item.choice, &item.choiceLegacy, &item.keyID, &item.marked); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan decks batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate decks batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainTitle, err1 := crypto.openText("decks", "title", item.threadID, item.keyID, item.title)
		plainQuestion, err2 := crypto.openOptText("decks", "question", item.threadID, item.keyID, item.question)
		plainChoice, err3 := crypto.openOptJSON("decks", "choice", item.threadID, item.keyID, item.choice)
		plainLegacy, err4 := crypto.openOptJSON("decks", "choice_legacy", item.threadID, item.keyID, item.choiceLegacy)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent && item.marked {
			res.Current++
			continue
		}
		marks, markErr := crypto.deckSearchMarks(ctx, querier, item.threadID, plainTitle)
		if markErr != nil {
			return res, fmt.Errorf("mark deck %d title: %w", item.id, markErr)
		}
		if plan == rowPlanVerifyCurrent {
			if _, execErr := querier.Exec(ctx, `UPDATE decks SET search_marks = $2 WHERE id = $1`, item.id, marks); execErr != nil {
				return res, fmt.Errorf("backfill deck %d search marks: %w", item.id, execErr)
			}
			res.Resealed++
			continue
		}
		sealed, sealErr := crypto.sealDeck(item.threadID, plainTitle, plainQuestion, plainChoice, plainLegacy)
		if sealErr != nil {
			return res, fmt.Errorf("seal deck %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE decks SET title = $2, question = $3, choice = $4, choice_legacy = $5, content_key_id = $6, search_marks = $7 WHERE id = $1
		`, item.id, sealed.title, sealed.question, nullableJSON(sealed.choice), nullableJSON(sealed.choiceLegacy), sealed.keyID, marks); execErr != nil {
			return res, fmt.Errorf("update deck %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func deckContentFilterSQL(target domain.ContentReencryptTarget, ring domain.SecretKeyRing, actionableOnly bool) (string, []any) {
	if target == domain.ContentReencryptTargetPlain || !actionableOnly {
		return actionableContentFilterSQL("", "", target, ring, actionableOnly, 3)
	}
	return " AND (content_key_id IS NULL OR content_key_id = ANY($3::text[]) OR (content_key_id = $4 AND search_marks IS NULL))",
		[]any{sortedRingKeyIDs(ring, true), ring.ActiveKeyID}
}

func reencryptDeckRoundsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("dr", "", target, ring, actionableOnly, 4)
	args := append([]any{cursor.ID, cursor.SubID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT dr.deck_id, dr.round, d.thread_id, dr.title, dr.question, dr.panels, dr.content_key_id
		FROM deck_rounds dr
		JOIN decks d ON d.id = dr.deck_id
		WHERE (dr.deck_id, dr.round) > ($1, $2)`+filterSQL+`
		ORDER BY dr.deck_id ASC, dr.round ASC
		LIMIT $3
		FOR UPDATE OF dr
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock deck_rounds batch: %w", err)
	}
	type roundRow struct {
		deckID   int64
		round    int64
		threadID int64
		title    string
		question *string
		panels   []byte
		keyID    *string
	}
	var items []roundRow
	for rows.Next() {
		var item roundRow
		if scanErr := rows.Scan(&item.deckID, &item.round, &item.threadID, &item.title, &item.question, &item.panels, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan deck_rounds batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate deck_rounds batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.deckID
		res.NextCursor.SubID = item.round
		plan := planContentRow(target, ring, item.keyID, true)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainTitle, err1 := crypto.openText("deck_rounds", "title", item.threadID, item.keyID, item.title)
		plainQuestion, err2 := crypto.openOptText("deck_rounds", "question", item.threadID, item.keyID, item.question)
		plainPanels, err3 := crypto.openOptJSON("deck_rounds", "panels", item.threadID, item.keyID, item.panels)
		if err1 != nil || err2 != nil || err3 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		if len(plainPanels) == 0 {
			plainPanels = []byte("[]")
		}
		sealedTitle, key1, err1 := crypto.sealText("deck_rounds", "title", item.threadID, plainTitle)
		sealedQuestion, key2, err2 := crypto.sealOptText("deck_rounds", "question", item.threadID, plainQuestion)
		sealedPanels, key3, err3 := crypto.sealOptJSON("deck_rounds", "panels", item.threadID, plainPanels)
		if err1 != nil || err2 != nil || err3 != nil {
			return res, fmt.Errorf("seal deck_round (%d,%d): %w", item.deckID, item.round, firstNonNilErr(err1, err2, err3))
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE deck_rounds SET title = $3, question = $4, panels = $5, content_key_id = $6 WHERE deck_id = $1 AND round = $2
		`, item.deckID, item.round, sealedTitle, sealedQuestion, sealedPanels, firstKeyID(key1, key2, key3)); execErr != nil {
			return res, fmt.Errorf("update deck_round (%d,%d): %w", item.deckID, item.round, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

type blockReencryptRow struct {
	id          int64
	threadID    int64
	content     *string
	caption     *string
	choices     []byte
	keyID       *string
	searchMarks []int64
}

func loadBlocksBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) ([]blockReencryptRow, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("b", "b.content IS NOT NULL OR b.caption IS NOT NULL OR b.choices IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT b.id, b.thread_id, b.content, b.caption, b.choices, b.content_key_id, b.search_marks
		FROM blocks b
		WHERE b.id > $1`+filterSQL+`
		ORDER BY b.id ASC
		LIMIT $2
		FOR UPDATE OF b
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock blocks batch: %w", err)
	}
	defer rows.Close()
	var items []blockReencryptRow
	for rows.Next() {
		var item blockReencryptRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.content, &item.caption, &item.choices, &item.keyID, &item.searchMarks); scanErr != nil {
			return nil, fmt.Errorf("scan blocks batch: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate blocks batch: %w", err)
	}
	return items, nil
}

func applyBlockReencryptRow(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	crypto contentCrypto,
	item blockReencryptRow,
	res *contentports.ContentBatchResult,
) error {
	res.NextCursor.ID = item.id
	hasContent := item.content != nil || item.caption != nil || len(item.choices) > 0
	plan := planContentRow(target, ring, item.keyID, hasContent)
	if plan == rowPlanCurrent {
		res.Current++
		return nil
	}
	plainContent, err1 := crypto.openOptText("blocks", "content", item.threadID, item.keyID, item.content)
	plainCaption, err2 := crypto.openOptText("blocks", "caption", item.threadID, item.keyID, item.caption)
	plainChoices, err3 := crypto.openOptJSON("blocks", "choices", item.threadID, item.keyID, item.choices)
	if err1 != nil || err2 != nil || err3 != nil {
		res.Unreadable++
		return nil
	}
	sealed, sealErr := crypto.sealBlock(ctx, querier, item.threadID, plainContent, plainCaption, plainChoices)
	if sealErr != nil {
		return fmt.Errorf("seal block %d: %w", item.id, sealErr)
	}
	if plan == rowPlanVerifyCurrent {
		if len(item.searchMarks) == 0 && len(sealed.marks) > 0 {
			if _, execErr := querier.Exec(ctx, `UPDATE blocks SET search_marks = $2 WHERE id = $1`, item.id, sealed.marks); execErr != nil {
				return fmt.Errorf("backfill block %d search marks: %w", item.id, execErr)
			}
			res.Resealed++
			return nil
		}
		res.Current++
		return nil
	}
	if _, execErr := querier.Exec(ctx, `
		UPDATE blocks SET content = $2, caption = $3, choices = $4, content_key_id = $5, search_marks = $6 WHERE id = $1
	`, item.id, sealed.content, sealed.caption, nullableJSON(sealed.choices), sealed.keyID, sealed.marks); execErr != nil {
		return fmt.Errorf("update block %d: %w", item.id, execErr)
	}
	recordReencryptPlanOutcome(res, plan)
	return nil
}

func reencryptBlocksBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	items, err := loadBlocksBatch(ctx, querier, target, ring, cursor, limit, actionableOnly)
	if err != nil {
		return contentports.ContentBatchResult{}, err
	}
	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		if err := applyBlockReencryptRow(ctx, querier, target, ring, crypto, item, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func reencryptBlockVersionsBatch(
	ctx context.Context,
	querier Querier,
	target domain.ContentReencryptTarget,
	ring domain.SecretKeyRing,
	cursor contentports.ContentBatchCursor,
	limit int,
	actionableOnly bool,
) (contentports.ContentBatchResult, error) {
	filterSQL, extraArgs := actionableContentFilterSQL("bv", "bv.content IS NOT NULL OR bv.caption IS NOT NULL", target, ring, actionableOnly, 3)
	args := append([]any{cursor.ID, limit}, extraArgs...)
	rows, err := querier.Query(ctx, `
		SELECT bv.id, b.thread_id, bv.content, bv.caption, bv.content_key_id
		FROM block_versions bv
		JOIN blocks b ON b.id = bv.block_id
		WHERE bv.id > $1`+filterSQL+`
		ORDER BY bv.id ASC
		LIMIT $2
		FOR UPDATE OF bv
	`, args...)
	if err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("lock block_versions batch: %w", err)
	}
	type verRow struct {
		id       int64
		threadID int64
		content  *string
		caption  *string
		keyID    *string
	}
	var items []verRow
	for rows.Next() {
		var item verRow
		if scanErr := rows.Scan(&item.id, &item.threadID, &item.content, &item.caption, &item.keyID); scanErr != nil {
			rows.Close()
			return contentports.ContentBatchResult{}, fmt.Errorf("scan block_versions batch: %w", scanErr)
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return contentports.ContentBatchResult{}, fmt.Errorf("iterate block_versions batch: %w", err)
	}

	res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
	crypto := cryptoForReencryptTarget(target, ring)
	for _, item := range items {
		res.NextCursor.ID = item.id
		plan := planContentRow(target, ring, item.keyID, item.content != nil || item.caption != nil)
		if plan == rowPlanCurrent {
			res.Current++
			continue
		}
		plainContent, err1 := crypto.openOptText("block_versions", "content", item.threadID, item.keyID, item.content)
		plainCaption, err2 := crypto.openOptText("block_versions", "caption", item.threadID, item.keyID, item.caption)
		if err1 != nil || err2 != nil {
			res.Unreadable++
			continue
		}
		if plan == rowPlanVerifyCurrent {
			res.Current++
			continue
		}
		sealed, sealErr := crypto.sealBlockVersion(item.threadID, plainContent, plainCaption)
		if sealErr != nil {
			return res, fmt.Errorf("seal block_version %d: %w", item.id, sealErr)
		}
		if _, execErr := querier.Exec(ctx, `
			UPDATE block_versions SET content = $2, caption = $3, content_key_id = $4 WHERE id = $1
		`, item.id, sealed.content, sealed.caption, sealed.keyID); execErr != nil {
			return res, fmt.Errorf("update block_version %d: %w", item.id, execErr)
		}
		recordReencryptPlanOutcome(&res, plan)
	}
	return res, nil
}

func firstNonNilErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
