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

func loadDeckRoundRecord(ctx context.Context, q Querier, deckID int64, round int) (*deckRoundRecord, error) {
	var (
		rec    deckRoundRecord
		panels []byte
	)
	err := q.QueryRow(ctx, `
		SELECT title, question, nature, panels FROM deck_rounds WHERE deck_id = $1 AND round = $2
	`, deckID, round).Scan(&rec.title, &rec.question, &rec.nature, &panels)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load round %d of deck %d: %w", round, deckID, err)
	}
	if err := json.Unmarshal(panels, &rec.panels); err != nil {
		return nil, fmt.Errorf("decode round %d of deck %d: %w", round, deckID, err)
	}
	return &rec, nil
}

func recordedRoundBlocks(ctx context.Context, q Querier, rec *deckRoundRecord, current []domain.Block, deckChoices []domain.DeckChoice) ([]domain.Block, error) {
	byID := make(map[int64]domain.Block, len(current))
	for _, b := range current {
		byID[b.ID] = b
	}
	out := make([]domain.Block, 0, len(rec.panels))
	edited := make(map[int64]bool, len(rec.panels))
	for _, p := range rec.panels {
		b, ok := byID[p.ID]
		if !ok {
			continue
		}
		changed, err := applyRecordedVersion(ctx, q, &b, p.Version)
		if err != nil {
			return nil, err
		}
		edited[b.ID] = changed
		b.Position = p.Position
		b.Beside = p.Beside
		b.PanelID = p.PanelID
		b.Recommended = p.Recommended
		b.ArchivedAt, b.ArchivedBy = nil, nil
		b.Choices = domain.BlockChoices(b.Type, b.Content, p.storedChoices(), rec.nature, deckChoices)
		out = append(out, b)
	}
	domain.ServeCurrentVersions(out, current, edited)
	domain.ArrangeRecordedPanels(out)
	return out, nil
}

func applyRecordedVersion(ctx context.Context, q Querier, b *domain.Block, version int) (bool, error) {
	var (
		content, caption, status           *string
		attID, attThreadID, attSize        *int64
		attName, attType, attKeyID         *string
		at                                 time.Time
		firstEdit                          *int
		chosenBy                           *int64
		chosenAt                           *time.Time
	)
	err := q.QueryRow(ctx, `
		SELECT v.content, v.attachment_id, v.caption, v.status, v.at,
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
	`, b.ID, version).Scan(&content, &attID, &caption, &status, &at, &attThreadID, &attName, &attType, &attSize, &attKeyID, &firstEdit, &chosenBy, &chosenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load version %d of block %d: %w", version, b.ID, err)
	}
	b.Version, b.RecordedAt = version, version
	if firstEdit != nil {
		b.FirstEdit = *firstEdit
	}
	b.Content = content
	b.AttachmentID = attID
	b.Caption = caption
	b.Status = status
	b.UpdatedAt = at
	if chosenBy != nil && chosenAt != nil {
		b.UpdatedBy, b.UpdatedAt = *chosenBy, *chosenAt
	}
	b.Attachment = nil
	columns := blockNullableColumns{attThreadID: attThreadID, attName: attName, attCT: attType, attSize: attSize, attKeyID: attKeyID}
	if attName != nil {
		columns.attID = attID
	}
	hydrateBlockAttachment(b, columns)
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
