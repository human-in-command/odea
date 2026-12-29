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

type deckRoundRecord struct {
	title    string
	question *string
	nature   string
	panels   []deckRoundPanel
}

type deckRoundPanel struct {
	ID          int64           `json:"id"`
	Version     int             `json:"version"`
	Position    int             `json:"position"`
	Beside      *bool           `json:"beside"`
	PanelID     *int64          `json:"panel_id"`
	Choices     json.RawMessage `json:"choices"`
	Recommended *int            `json:"recommended"`
}

func (p deckRoundPanel) storedChoices() []byte {
	if string(p.Choices) == "null" {
		return nil
	}
	return p.Choices
}

func (r *ContentRepo) recordDeckRound(ctx context.Context, querier Querier, deckID int64) error {
	var (
		threadID int64
		round    int
		title    string
		question *string
		nature   string
		deckKey  *string
	)
	if err := querier.QueryRow(ctx, `
		SELECT thread_id, round, title, question, nature, content_key_id
		FROM decks
		WHERE id = $1
	`, deckID).Scan(&threadID, &round, &title, &question, &nature, &deckKey); err != nil {
		return fmt.Errorf("load deck %d for round record: %w", deckID, err)
	}
	plainTitle, err := r.crypto.openText("decks", "title", threadID, deckKey, title)
	if err != nil {
		return fmt.Errorf("decrypt deck %d title for round record: %w", deckID, err)
	}
	plainQuestion, err := r.crypto.openOptText("decks", "question", threadID, deckKey, question)
	if err != nil {
		return fmt.Errorf("decrypt deck %d question for round record: %w", deckID, err)
	}
	rows, err := querier.Query(ctx, `
		SELECT id, thread_id, version, position, beside, panel_id, choices, recommended, content_key_id
		FROM blocks
		WHERE deck_id = $1 AND archived_at IS NULL
		ORDER BY position, id
	`, deckID)
	if err != nil {
		return fmt.Errorf("load live blocks of deck %d for round record: %w", deckID, err)
	}
	panels := make([]deckRoundPanel, 0)
	for rows.Next() {
		var (
			panel      deckRoundPanel
			bThreadID  int64
			rawChoices []byte
			bKeyID     *string
		)
		if err := rows.Scan(&panel.ID, &bThreadID, &panel.Version, &panel.Position, &panel.Beside, &panel.PanelID, &rawChoices, &panel.Recommended, &bKeyID); err != nil {
			rows.Close()
			return fmt.Errorf("scan block of deck %d for round record: %w", deckID, err)
		}
		plainChoices, err := r.crypto.openOptJSON("blocks", "choices", bThreadID, bKeyID, rawChoices)
		if err != nil {
			rows.Close()
			return fmt.Errorf("decrypt block %d choices for round record: %w", panel.ID, err)
		}
		if len(plainChoices) > 0 {
			panel.Choices = json.RawMessage(plainChoices)
		} else {
			panel.Choices = json.RawMessage("null")
		}
		panels = append(panels, panel)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate blocks of deck %d for round record: %w", deckID, err)
	}
	panelsJSON, err := json.Marshal(panels)
	if err != nil {
		return fmt.Errorf("encode round %d panels of deck %d: %w", round, deckID, err)
	}
	sealedTitle, key1, err := r.crypto.sealText("deck_rounds", "title", threadID, plainTitle)
	if err != nil {
		return fmt.Errorf("seal round %d title of deck %d: %w", round, deckID, err)
	}
	sealedQuestion, key2, err := r.crypto.sealOptText("deck_rounds", "question", threadID, plainQuestion)
	if err != nil {
		return fmt.Errorf("seal round %d question of deck %d: %w", round, deckID, err)
	}
	sealedPanels, key3, err := r.crypto.sealOptJSON("deck_rounds", "panels", threadID, panelsJSON)
	if err != nil {
		return fmt.Errorf("seal round %d panels of deck %d: %w", round, deckID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO deck_rounds (deck_id, round, title, question, nature, panels, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (deck_id, round) DO NOTHING
	`, deckID, round, sealedTitle, sealedQuestion, nature, sealedPanels, firstKeyID(key1, key2, key3)); err != nil {
		return fmt.Errorf("record round %d of deck %d: %w", round, deckID, err)
	}
	return nil
}

func (r *ContentRepo) loadDeckRoundRecord(ctx context.Context, querier Querier, deckID, deckThreadID int64, round int) (*deckRoundRecord, error) {
	var (
		rec    deckRoundRecord
		panels []byte
		keyID  *string
	)
	err := querier.QueryRow(ctx, `
		SELECT title, question, nature, panels, content_key_id FROM deck_rounds WHERE deck_id = $1 AND round = $2
	`, deckID, round).Scan(&rec.title, &rec.question, &rec.nature, &panels, &keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load round %d of deck %d: %w", round, deckID, err)
	}
	if rec.title, err = r.crypto.openText("deck_rounds", "title", deckThreadID, keyID, rec.title); err != nil {
		return nil, fmt.Errorf("decrypt round %d title of deck %d: %w", round, deckID, err)
	}
	if rec.question, err = r.crypto.openOptText("deck_rounds", "question", deckThreadID, keyID, rec.question); err != nil {
		return nil, fmt.Errorf("decrypt round %d question of deck %d: %w", round, deckID, err)
	}
	if panels, err = r.crypto.openOptJSON("deck_rounds", "panels", deckThreadID, keyID, panels); err != nil {
		return nil, fmt.Errorf("decrypt round %d panels of deck %d: %w", round, deckID, err)
	}
	if err := json.Unmarshal(panels, &rec.panels); err != nil {
		return nil, fmt.Errorf("decode round %d of deck %d: %w", round, deckID, err)
	}
	return &rec, nil
}

func (r *ContentRepo) recordedRoundBlocks(ctx context.Context, querier Querier, rec *deckRoundRecord, current []domain.Block, deckChoices []domain.DeckChoice) ([]domain.Block, error) {
	byID := make(map[int64]domain.Block, len(current))
	for _, blk := range current {
		byID[blk.ID] = blk
	}
	out := make([]domain.Block, 0, len(rec.panels))
	edited := make(map[int64]bool, len(rec.panels))
	for _, panel := range rec.panels {
		blk, ok := byID[panel.ID]
		if !ok {
			continue
		}
		changed, err := r.applyRecordedVersion(ctx, querier, &blk, panel.Version)
		if err != nil {
			return nil, err
		}
		edited[blk.ID] = changed
		blk.Position = panel.Position
		blk.Beside = panel.Beside
		blk.PanelID = panel.PanelID
		blk.Recommended = panel.Recommended
		blk.ArchivedAt, blk.ArchivedBy = nil, nil
		blk.Choices = domain.BlockChoices(blk.Type, blk.Content, panel.storedChoices(), rec.nature, deckChoices)
		out = append(out, blk)
	}
	domain.ServeCurrentVersions(out, current, edited)
	domain.ArrangeRecordedPanels(out)
	return out, nil
}

func (r *ContentRepo) applyRecordedVersion(ctx context.Context, querier Querier, blk *domain.Block, version int) (bool, error) {
	var (
		content, caption, status    *string
		verKeyID                    *string
		attID, attThreadID, attSize *int64
		attName, attType, attKeyID  *string
		verAt                       time.Time
		firstEdit                   *int
		chosenBy                    *int64
		chosenAt                    *time.Time
	)
	err := querier.QueryRow(ctx, `
		SELECT v.content, v.attachment_id, v.caption, v.status, v.at, v.content_key_id,
		       att.thread_id, att.name, att.content_type, att.size_bytes, att.content_key_id,
		       (SELECT MIN(e.version) FROM block_versions e
		        WHERE e.block_id = v.block_id AND e.version > v.version AND e.operation = 'edit'),
		       c.by_agent, c.at
		FROM block_versions v
		LEFT JOIN attachments att ON att.id = v.attachment_id
		LEFT JOIN LATERAL (
		    SELECT s.by_agent, s.at FROM block_versions s JOIN agents a ON a.id = s.by_agent
		    WHERE s.block_id = v.block_id AND s.version <= v.version AND s.operation = 'status'
		      AND a.agent_type = 'human' AND s.status = v.status
		    ORDER BY s.version DESC LIMIT 1
		) c ON TRUE
		WHERE v.block_id = $1 AND v.version = $2
	`, blk.ID, version).Scan(&content, &attID, &caption, &status, &verAt, &verKeyID, &attThreadID, &attName, &attType, &attSize, &attKeyID, &firstEdit, &chosenBy, &chosenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load version %d of block %d: %w", version, blk.ID, err)
	}
	if content, err = r.crypto.openOptText("block_versions", "content", blk.ThreadID, verKeyID, content); err != nil {
		return false, fmt.Errorf("decrypt version %d content of block %d: %w", version, blk.ID, err)
	}
	if caption, err = r.crypto.openOptText("block_versions", "caption", blk.ThreadID, verKeyID, caption); err != nil {
		return false, fmt.Errorf("decrypt version %d caption of block %d: %w", version, blk.ID, err)
	}
	blk.Version, blk.RecordedAt = version, version
	if firstEdit != nil {
		blk.FirstEdit = *firstEdit
	}
	blk.Content = content
	blk.AttachmentID = attID
	blk.Caption = caption
	blk.Status = status
	blk.UpdatedAt = verAt
	if chosenBy != nil && chosenAt != nil {
		blk.UpdatedBy, blk.UpdatedAt = *chosenBy, *chosenAt
	}
	blk.Attachment = nil
	columns := blockNullableColumns{attThreadID: attThreadID, attName: attName, attCT: attType, attSize: attSize, attKeyID: attKeyID}
	if attName != nil {
		columns.attID = attID
	}
	hydrateBlockAttachment(blk, columns)
	return firstEdit != nil, nil
}

func humanAuthors(ctx context.Context, q Querier, blocks []domain.Block) ([]int64, error) {
	ids := make([]int64, 0, len(blocks))
	for _, b := range blocks {
		ids = append(ids, b.CreatedBy)
		if b.ArchivedBy != nil {
			ids = append(ids, *b.ArchivedBy)
		}
	}
	rows, err := q.Query(ctx, `SELECT id FROM agents WHERE id = ANY($1::bigint[]) AND agent_type = 'human'`, ids)
	if err != nil {
		return nil, fmt.Errorf("list the readers among authors: %w", err)
	}
	humans, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("scan the readers among authors: %w", err)
	}
	return humans, nil
}
