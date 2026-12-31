package postgres

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type sealedBlockValues struct {
	content *string
	caption *string
	choices []byte
	keyID   *string
	marks   []int64
}

type sealedVersionValues struct {
	content *string
	caption *string
	keyID   *string
}

type sealedDeckValues struct {
	title        string
	question     *string
	choice       []byte
	choiceLegacy []byte
	keyID        *string
}

type sealedProposalValues struct {
	content        *string
	caption        *string
	reason         *string
	decisionReason *string
	keyID          *string
}

func (c contentCrypto) sealText(table, col string, threadID int64, plain string) (string, *string, error) {
	return domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope(table, col, threadID), plain)
}

func (c contentCrypto) sealOptText(table, col string, threadID int64, plain *string) (*string, *string, error) {
	if plain == nil {
		return nil, nil, nil
	}
	stored, keyID, err := c.sealText(table, col, threadID, *plain)
	if err != nil {
		return nil, nil, err
	}
	return &stored, keyID, nil
}

func (c contentCrypto) sealOptJSON(table, col string, threadID int64, plain []byte) ([]byte, *string, error) {
	trimmed := bytes.TrimSpace(plain)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil, nil
	}
	return domain.WriteStoredContentJSON(c.mode, c.ring, domain.ThreadContentScope(table, col, threadID), plain)
}

func (c contentCrypto) openText(table, col string, threadID int64, keyID *string, stored string) (string, error) {
	return domain.ReadStoredContent(c.ring, domain.ThreadContentScope(table, col, threadID), keyID, stored)
}

func (c contentCrypto) openOptText(table, col string, threadID int64, keyID *string, stored *string) (*string, error) {
	if stored == nil {
		return nil, nil
	}
	plain, err := c.openText(table, col, threadID, keyID, *stored)
	if err != nil {
		return nil, err
	}
	return &plain, nil
}

func (c contentCrypto) openOptJSON(table, col string, threadID int64, keyID *string, stored []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(stored)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return stored, nil
	}
	return domain.ReadStoredContentJSON(c.ring, domain.ThreadContentScope(table, col, threadID), keyID, stored)
}

func firstKeyID(keys ...*string) *string {
	for _, key := range keys {
		if key != nil {
			return key
		}
	}
	return nil
}

func (c contentCrypto) sealBlock(ctx context.Context, querier Querier, threadID int64, content, caption *string, choices []byte) (sealedBlockValues, error) {
	sealedContent, key1, err := c.sealOptText("blocks", "content", threadID, content)
	if err != nil {
		return sealedBlockValues{}, fmt.Errorf("seal block content: %w", err)
	}
	sealedCaption, key2, err := c.sealOptText("blocks", "caption", threadID, caption)
	if err != nil {
		return sealedBlockValues{}, fmt.Errorf("seal block caption: %w", err)
	}
	sealedChoices, key3, err := c.sealOptJSON("blocks", "choices", threadID, choices)
	if err != nil {
		return sealedBlockValues{}, fmt.Errorf("seal block choices: %w", err)
	}
	marks, err := c.blockSearchMarks(ctx, querier, threadID, content, caption)
	if err != nil {
		return sealedBlockValues{}, err
	}
	return sealedBlockValues{
		content: sealedContent,
		caption: sealedCaption,
		choices: sealedChoices,
		keyID:   firstKeyID(key1, key2, key3),
		marks:   marks,
	}, nil
}

func (c contentCrypto) sealBlockVersion(threadID int64, content, caption *string) (sealedVersionValues, error) {
	sealedContent, key1, err := c.sealOptText("block_versions", "content", threadID, content)
	if err != nil {
		return sealedVersionValues{}, fmt.Errorf("seal block version content: %w", err)
	}
	sealedCaption, key2, err := c.sealOptText("block_versions", "caption", threadID, caption)
	if err != nil {
		return sealedVersionValues{}, fmt.Errorf("seal block version caption: %w", err)
	}
	return sealedVersionValues{content: sealedContent, caption: sealedCaption, keyID: firstKeyID(key1, key2)}, nil
}

func (c contentCrypto) sealDeck(threadID int64, title string, question *string, choice, choiceLegacy []byte) (sealedDeckValues, error) {
	sealedTitle, key1, err := c.sealText("decks", "title", threadID, title)
	if err != nil {
		return sealedDeckValues{}, fmt.Errorf("seal deck title: %w", err)
	}
	sealedQuestion, key2, err := c.sealOptText("decks", "question", threadID, question)
	if err != nil {
		return sealedDeckValues{}, fmt.Errorf("seal deck question: %w", err)
	}
	sealedChoice, key3, err := c.sealOptJSON("decks", "choice", threadID, choice)
	if err != nil {
		return sealedDeckValues{}, fmt.Errorf("seal deck choice: %w", err)
	}
	sealedLegacy, key4, err := c.sealOptJSON("decks", "choice_legacy", threadID, choiceLegacy)
	if err != nil {
		return sealedDeckValues{}, fmt.Errorf("seal deck choice_legacy: %w", err)
	}
	return sealedDeckValues{
		title:        sealedTitle,
		question:     sealedQuestion,
		choice:       sealedChoice,
		choiceLegacy: sealedLegacy,
		keyID:        firstKeyID(key1, key2, key3, key4),
	}, nil
}

func (c contentCrypto) sealProposal(threadID int64, content, caption, reason, decisionReason *string) (sealedProposalValues, error) {
	sealedContent, key1, err := c.sealOptText("block_proposals", "content", threadID, content)
	if err != nil {
		return sealedProposalValues{}, fmt.Errorf("seal proposal content: %w", err)
	}
	sealedCaption, key2, err := c.sealOptText("block_proposals", "caption", threadID, caption)
	if err != nil {
		return sealedProposalValues{}, fmt.Errorf("seal proposal caption: %w", err)
	}
	sealedReason, key3, err := c.sealOptText("block_proposals", "reason", threadID, reason)
	if err != nil {
		return sealedProposalValues{}, fmt.Errorf("seal proposal reason: %w", err)
	}
	sealedDecision, key4, err := c.sealOptText("block_proposals", "decision_reason", threadID, decisionReason)
	if err != nil {
		return sealedProposalValues{}, fmt.Errorf("seal proposal decision_reason: %w", err)
	}
	return sealedProposalValues{
		content:        sealedContent,
		caption:        sealedCaption,
		reason:         sealedReason,
		decisionReason: sealedDecision,
		keyID:          firstKeyID(key1, key2, key3, key4),
	}, nil
}

func (c contentCrypto) updateDeckPreservingRow(ctx context.Context, querier Querier, deckID int64, newTitle *string, setQuestion bool, newQuestion *string) error {
	var (
		threadID     int64
		title        string
		question     *string
		choice       []byte
		choiceLegacy []byte
		oldKeyID     *string
	)
	if err := querier.QueryRow(ctx, `
		SELECT thread_id, title, question, choice, choice_legacy, content_key_id
		FROM decks
		WHERE id = $1
		FOR UPDATE
	`, deckID).Scan(&threadID, &title, &question, &choice, &choiceLegacy, &oldKeyID); err != nil {
		return fmt.Errorf("load deck %d for update: %w", deckID, err)
	}
	var plainTitle string
	if newTitle != nil {
		plainTitle = *newTitle
	} else {
		var err error
		if plainTitle, err = c.openText("decks", "title", threadID, oldKeyID, title); err != nil {
			return fmt.Errorf("decrypt deck %d title: %w", deckID, err)
		}
	}
	var plainQuestion *string
	if setQuestion {
		plainQuestion = newQuestion
	} else {
		var err error
		if plainQuestion, err = c.openOptText("decks", "question", threadID, oldKeyID, question); err != nil {
			return fmt.Errorf("decrypt deck %d question: %w", deckID, err)
		}
	}
	plainChoice, err := c.openOptJSON("decks", "choice", threadID, oldKeyID, choice)
	if err != nil {
		return fmt.Errorf("decrypt deck %d choice: %w", deckID, err)
	}
	plainLegacy, err := c.openOptJSON("decks", "choice_legacy", threadID, oldKeyID, choiceLegacy)
	if err != nil {
		return fmt.Errorf("decrypt deck %d choice_legacy: %w", deckID, err)
	}
	sealed, err := c.sealDeck(threadID, plainTitle, plainQuestion, plainChoice, plainLegacy)
	if err != nil {
		return fmt.Errorf("seal deck %d: %w", deckID, err)
	}
	marks, err := c.deckSearchMarks(ctx, querier, threadID, plainTitle)
	if err != nil {
		return fmt.Errorf("mark deck %d title: %w", deckID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE decks
		SET title = $1, question = $2, choice = $3, choice_legacy = $4, content_key_id = $5, search_marks = $6
		WHERE id = $7
	`, sealed.title, sealed.question, sealed.choice, sealed.choiceLegacy, sealed.keyID, marks, deckID); err != nil {
		return fmt.Errorf("update deck %d: %w", deckID, err)
	}
	return nil
}

func (c contentCrypto) blockSearchMarks(ctx context.Context, querier Querier, threadID int64, content, caption *string) ([]int64, error) {
	if c.mode != domain.ContentEncryptionOn {
		return nil, nil
	}
	var texts []string
	if content != nil && *content != "" {
		texts = append(texts, *content)
	}
	if caption != nil && *caption != "" {
		texts = append(texts, *caption)
	}
	if len(texts) == 0 {
		return nil, nil
	}
	var tenant searchTenantScope
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(owner_user_id, 0), COALESCE(team_id, 0)
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&tenant.ownerUserID, &tenant.teamID); err != nil {
		return nil, fmt.Errorf("load thread %d search scope: %w", threadID, err)
	}
	domScope, ok := tenant.toDomain()
	if !ok {
		return nil, nil
	}
	marks, err := domain.SearchMarks(c.ring, domScope, texts...)
	if err != nil {
		return nil, fmt.Errorf("compute block search marks for thread %d: %w", threadID, err)
	}
	return marks, nil
}

func (c contentCrypto) deckSearchMarks(ctx context.Context, querier Querier, threadID int64, title string) ([]int64, error) {
	if c.mode != domain.ContentEncryptionOn {
		return nil, nil
	}
	marks, err := c.blockSearchMarks(ctx, querier, threadID, &title, nil)
	if err != nil {
		return nil, err
	}
	if marks == nil {
		return []int64{}, nil
	}
	return marks, nil
}

func loadBlockThreadID(ctx context.Context, querier Querier, blockID int64) (int64, error) {
	var threadID int64
	if err := querier.QueryRow(ctx, `SELECT thread_id FROM blocks WHERE id = $1`, blockID).Scan(&threadID); err != nil {
		return 0, fmt.Errorf("load thread id of block %d: %w", blockID, err)
	}
	return threadID, nil
}

func loadBlockThreadAndRound(ctx context.Context, querier Querier, blockID int64) (int64, int, error) {
	var (
		threadID int64
		round    int
	)
	if err := querier.QueryRow(ctx, `
		SELECT b.thread_id, d.round
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.id = $1
	`, blockID).Scan(&threadID, &round); err != nil {
		return 0, 0, fmt.Errorf("load thread and round of block %d: %w", blockID, err)
	}
	if round <= 0 {
		round = 1
	}
	return threadID, round, nil
}

func (c contentCrypto) decryptDocumentBody(docThreadID int64, docContent string, docKeyID *string, fbContent *string, fbThreadID *int64, fbKeyID *string) (string, error) {
	if fbContent != nil && fbThreadID != nil {
		return c.openText("blocks", "content", *fbThreadID, fbKeyID, *fbContent)
	}
	return c.openText("documents", "content", docThreadID, docKeyID, docContent)
}

type panelUpdatedBlockRow struct {
	id, threadID int64
	version      int
	round        int
	content      *string
	attachmentID *int64
	caption      *string
	position     int
	status       *string
	keyID        *string
}

func collectPanelUpdatedRows(rows pgx.Rows) ([]panelUpdatedBlockRow, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (panelUpdatedBlockRow, error) {
		var upd panelUpdatedBlockRow
		err := row.Scan(&upd.id, &upd.threadID, &upd.version, &upd.round, &upd.content, &upd.attachmentID, &upd.caption, &upd.position, &upd.status, &upd.keyID)
		return upd, err
	})
}

func (r *ContentRepo) insertPanelBlockVersions(ctx context.Context, querier Querier, rows []panelUpdatedBlockRow, operation string, archived bool, agentID int64, sessionID *int64, now time.Time) error {
	for _, row := range rows {
		plainContent, err := r.crypto.openOptText("blocks", "content", row.threadID, row.keyID, row.content)
		if err != nil {
			return fmt.Errorf("decrypt block %d content for %s version: %w", row.id, operation, err)
		}
		plainCaption, err := r.crypto.openOptText("blocks", "caption", row.threadID, row.keyID, row.caption)
		if err != nil {
			return fmt.Errorf("decrypt block %d caption for %s version: %w", row.id, operation, err)
		}
		sealedVer, err := r.crypto.sealBlockVersion(row.threadID, plainContent, plainCaption)
		if err != nil {
			return err
		}
		if _, err := querier.Exec(ctx, `
			INSERT INTO block_versions (block_id, version, round, operation, content, attachment_id, caption, position, archived, status, by_agent, by_session, at, content_key_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		`, row.id, row.version, row.round, operation, sealedVer.content, row.attachmentID, sealedVer.caption, row.position, archived, row.status, agentID, sessionID, now, sealedVer.keyID); err != nil {
			return err
		}
	}
	return nil
}

func (r *ContentRepo) sealBlockPreservingChoices(ctx context.Context, querier Querier, blockID int64, content, caption *string) (sealedBlockValues, error) {
	var (
		threadID   int64
		oldChoices []byte
		oldKeyID   *string
	)
	if err := querier.QueryRow(ctx, `SELECT thread_id, choices, content_key_id FROM blocks WHERE id = $1`, blockID).Scan(&threadID, &oldChoices, &oldKeyID); err != nil {
		return sealedBlockValues{}, fmt.Errorf("load block %d choices for update: %w", blockID, err)
	}
	plainChoices, err := r.crypto.openOptJSON("blocks", "choices", threadID, oldKeyID, oldChoices)
	if err != nil {
		return sealedBlockValues{}, fmt.Errorf("decrypt block %d choices: %w", blockID, err)
	}
	return r.crypto.sealBlock(ctx, querier, threadID, content, caption, plainChoices)
}

func (r *ContentRepo) settleOlderReadBlocks(ctx context.Context, querier Querier, deckID int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE blocks
		SET choices = '[]'
		WHERE deck_id = $1 AND choices IS NULL AND content_key_id IS NULL
	`, deckID); err != nil {
		return fmt.Errorf("settle older plain blocks of deck %d: %w", deckID, err)
	}
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, content, caption, content_key_id
		FROM blocks
		WHERE deck_id = $1 AND choices IS NULL AND content_key_id IS NOT NULL
	`, deckID)
	if err != nil {
		return fmt.Errorf("load older encrypted blocks of deck %d: %w", deckID, err)
	}
	type encNullChoicesBlock struct {
		id, threadID     int64
		content, caption *string
		keyID            *string
	}
	blocks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (encNullChoicesBlock, error) {
		var item encNullChoicesBlock
		err := row.Scan(&item.id, &item.threadID, &item.content, &item.caption, &item.keyID)
		return item, err
	})
	if err != nil {
		return fmt.Errorf("scan older encrypted blocks of deck %d: %w", deckID, err)
	}
	for _, item := range blocks {
		plainContent, err := r.crypto.openOptText("blocks", "content", item.threadID, item.keyID, item.content)
		if err != nil {
			return fmt.Errorf("decrypt block %d content while settling choices: %w", item.id, err)
		}
		plainCaption, err := r.crypto.openOptText("blocks", "caption", item.threadID, item.keyID, item.caption)
		if err != nil {
			return fmt.Errorf("decrypt block %d caption while settling choices: %w", item.id, err)
		}
		sealedBlk, err := r.crypto.sealBlock(ctx, querier, item.threadID, plainContent, plainCaption, []byte("[]"))
		if err != nil {
			return fmt.Errorf("seal settled choices on block %d: %w", item.id, err)
		}
		if _, err := querier.Exec(ctx, `
			UPDATE blocks
			SET content = $1, caption = $2, choices = $3, content_key_id = $4, search_marks = $5
			WHERE id = $6
		`, sealedBlk.content, sealedBlk.caption, sealedBlk.choices, sealedBlk.keyID, sealedBlk.marks, item.id); err != nil {
			return fmt.Errorf("update settled block %d of deck %d: %w", item.id, deckID, err)
		}
	}
	return nil
}
