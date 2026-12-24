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

func recordedRoundBlocks(ctx context.Context, q Querier, rec *deckRoundRecord, current []domain.Block, deckChoices []domain.DeckChoice, round int) ([]domain.Block, error) {
	byID := make(map[int64]domain.Block, len(current))
	for _, b := range current {
		byID[b.ID] = b
	}
	out := make([]domain.Block, 0, len(rec.panels))
	for _, p := range rec.panels {
		b, ok := byID[p.ID]
		if !ok {
			continue
		}
		if err := applyRecordedVersion(ctx, q, &b, p.Version, round); err != nil {
			return nil, err
		}
		b.Position = p.Position
		b.Beside = p.Beside
		b.PanelID = p.PanelID
		b.Recommended = p.Recommended
		b.ArchivedAt, b.ArchivedBy = nil, nil
		b.Choices = domain.BlockChoices(b.Type, b.Content, p.storedChoices(), rec.nature, deckChoices)
		out = append(out, b)
	}
	domain.ArrangeRecordedPanels(out)
	return out, nil
}

func applyRecordedVersion(ctx context.Context, q Querier, b *domain.Block, version, round int) error {
	var (
		content, caption, status *string
		attID, attSize           *int64
		attName, attType         *string
		at                       time.Time
		latest                   int
	)
	err := q.QueryRow(ctx, `
		SELECT same.version, v.content, v.attachment_id, v.caption,
		       CASE WHEN later.id IS NULL THEN v.status ELSE later.status END,
		       COALESCE(later.at, v.at), att.name, att.content_type, att.size_bytes
		FROM block_versions v
		LEFT JOIN attachments att ON att.id = v.attachment_id
		CROSS JOIN LATERAL (
			SELECT MAX(s.version) AS version
			FROM block_versions s
			WHERE s.block_id = v.block_id AND s.version >= v.version
			  AND (s.version = v.version OR s.round <= $3)
			  AND (s.content, s.attachment_id, s.caption) IS NOT DISTINCT FROM (v.content, v.attachment_id, v.caption)
		) same
		LEFT JOIN LATERAL (
			SELECT l.id, l.status, l.at
			FROM block_versions l
			JOIN agents a ON a.id = l.by_agent
			WHERE l.block_id = v.block_id AND l.version > v.version AND l.round <= $3
			  AND l.operation = 'status' AND a.agent_type = 'human'
			ORDER BY l.version DESC
			LIMIT 1
		) later ON TRUE
		WHERE v.block_id = $1 AND v.version = $2
	`, b.ID, version, round).Scan(&latest, &content, &attID, &caption, &status, &at, &attName, &attType, &attSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load version %d of block %d: %w", version, b.ID, err)
	}
	b.Version = latest
	b.Content = content
	b.AttachmentID = attID
	b.Caption = caption
	b.Status = status
	b.UpdatedAt = at
	b.Attachment = nil
	columns := blockNullableColumns{attName: attName, attCT: attType, attSize: attSize}
	if attName != nil {
		columns.attID = attID
	}
	hydrateBlockAttachment(b, columns)
	return nil
}
