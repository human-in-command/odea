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
		SELECT id, title, content, content_key_id, place, created_at, updated_at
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
			keyID *string
			place string
		)
		if err := rows.Scan(&row.ID, &row.Title, &row.Content, &keyID, &place, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan preset: %w", err)
		}
		if row.Title, err = r.crypto.readContentText(domain.OwnerContentScope("presets", "title", ownerUserID), keyID, row.Title); err != nil {
			return nil, fmt.Errorf("open preset %d title: %w", row.ID, err)
		}
		if row.Content, err = r.crypto.readContentText(domain.OwnerContentScope("presets", "content", ownerUserID), keyID, row.Content); err != nil {
			return nil, fmt.Errorf("open preset %d content: %w", row.ID, err)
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
	sealed, err := r.crypto.sealPresetFields(ownerUserID, nil, title, content)
	if err != nil {
		return uiports.UIPresetRow{}, fmt.Errorf("create preset: %w", err)
	}
	row := uiports.UIPresetRow{
		Title:   title,
		Content: content,
		Place:   place,
	}
	err = r.q(ctx).QueryRow(ctx, `
		INSERT INTO presets (owner_user_id, title, content, content_key_id, place, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		RETURNING id, created_at, updated_at
	`, ownerUserID, sealed.title, sealed.content, sealed.keyID, string(place), now).Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		return uiports.UIPresetRow{}, fmt.Errorf("create preset: %w", err)
	}
	return row, nil
}

func (r *UIRepo) GetUIPreset(ctx context.Context, presetID, ownerUserID int64) (uiports.UIPresetRow, error) {
	var (
		row   = uiports.UIPresetRow{ID: presetID}
		keyID *string
		place string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT title, content, content_key_id, place, created_at, updated_at
		FROM presets
		WHERE id = $1 AND owner_user_id = $2
	`, presetID, ownerUserID).Scan(&row.Title, &row.Content, &keyID, &place, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIPresetRow{}, domain.ErrNotFound
		}
		return uiports.UIPresetRow{}, fmt.Errorf("load preset %d: %w", presetID, err)
	}
	if row.Title, err = r.crypto.readContentText(domain.OwnerContentScope("presets", "title", ownerUserID), keyID, row.Title); err != nil {
		return uiports.UIPresetRow{}, fmt.Errorf("open preset %d title: %w", presetID, err)
	}
	if row.Content, err = r.crypto.readContentText(domain.OwnerContentScope("presets", "content", ownerUserID), keyID, row.Content); err != nil {
		return uiports.UIPresetRow{}, fmt.Errorf("open preset %d content: %w", presetID, err)
	}
	row.Place = domain.PresetPlace(place)
	return row, nil
}

func (r *UIRepo) UpdateUIPreset(ctx context.Context, presetID, ownerUserID int64, title, content string, place domain.PresetPlace, updatedAt time.Time) error {
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := r.q(txCtx)
		var existingKeyID *string
		if err := q.QueryRow(txCtx, `
			SELECT content_key_id
			FROM presets
			WHERE id = $1 AND owner_user_id = $2
			FOR UPDATE
		`, presetID, ownerUserID).Scan(&existingKeyID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		sealed, err := r.crypto.sealPresetFields(ownerUserID, existingKeyID, title, content)
		if err != nil {
			return err
		}
		_, err = q.Exec(txCtx, `
			UPDATE presets SET title = $1, content = $2, content_key_id = $3, place = $4, updated_at = $5
			WHERE id = $6 AND owner_user_id = $7
		`, sealed.title, sealed.content, sealed.keyID, string(place), updatedAt, presetID, ownerUserID)
		return err
	})
	if err != nil {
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
