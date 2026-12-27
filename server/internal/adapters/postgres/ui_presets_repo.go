package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIPresetsRepository = (*UIRepo)(nil)

func (r *UIRepo) ListUIPresets(ctx context.Context, ownerUserID int64) ([]uiports.UIPresetRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, title, content, place, created_at, updated_at
		FROM presets
		WHERE owner_user_id = $1
		ORDER BY id ASC
	`, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list presets: %w", err)
	}
	defer rows.Close()
	items := make([]uiports.UIPresetRow, 0)
	for rows.Next() {
		var (
			row   uiports.UIPresetRow
			place string
		)
		if err := rows.Scan(&row.ID, &row.Title, &row.Content, &place, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan preset: %w", err)
		}
		row.Place = domain.PresetPlace(place)
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate presets: %w", err)
	}
	slices.SortFunc(items, func(a, b uiports.UIPresetRow) int {
		if c := cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return items, nil
}

func (r *UIRepo) CreateUIPreset(ctx context.Context, ownerUserID int64, title, content string, place domain.PresetPlace, now time.Time) (uiports.UIPresetRow, error) {
	row := uiports.UIPresetRow{
		Title:   title,
		Content: content,
		Place:   place,
	}
	err := r.q(ctx).QueryRow(ctx, `
		INSERT INTO presets (owner_user_id, title, content, place, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id, created_at, updated_at
	`, ownerUserID, title, content, string(place), now).Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		return uiports.UIPresetRow{}, fmt.Errorf("create preset: %w", err)
	}
	return row, nil
}

func (r *UIRepo) GetUIPreset(ctx context.Context, presetID, ownerUserID int64) (uiports.UIPresetRow, error) {
	var (
		row   = uiports.UIPresetRow{ID: presetID}
		place string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT title, content, place, created_at, updated_at
		FROM presets
		WHERE id = $1 AND owner_user_id = $2
	`, presetID, ownerUserID).Scan(&row.Title, &row.Content, &place, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIPresetRow{}, domain.ErrNotFound
		}
		return uiports.UIPresetRow{}, fmt.Errorf("load preset %d: %w", presetID, err)
	}
	row.Place = domain.PresetPlace(place)
	return row, nil
}

func (r *UIRepo) UpdateUIPreset(ctx context.Context, presetID, ownerUserID int64, title, content string, place domain.PresetPlace, updatedAt time.Time) error {
	if _, err := r.q(ctx).Exec(ctx, `
		UPDATE presets SET title = $1, content = $2, place = $3, updated_at = $4
		WHERE id = $5 AND owner_user_id = $6
	`, title, content, string(place), updatedAt, presetID, ownerUserID); err != nil {
		return fmt.Errorf("update preset %d: %w", presetID, err)
	}
	return nil
}

func (r *UIRepo) DeleteUIPreset(ctx context.Context, presetID, ownerUserID int64) (bool, error) {
	tag, err := r.q(ctx).Exec(ctx, `DELETE FROM presets WHERE id = $1 AND owner_user_id = $2`, presetID, ownerUserID)
	if err != nil {
		return false, fmt.Errorf("delete preset %d: %w", presetID, err)
	}
	return tag.RowsAffected() > 0, nil
}
