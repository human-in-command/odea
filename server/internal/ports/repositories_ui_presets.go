package ports

import (
	"context"
	"time"
)

// UIPresetRow holds a persisted operator prompt preset.
type UIPresetRow struct {
	ID        int64
	Title     string
	Content   string
	Place     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// UIPresetsRepository persists operator prompt presets for /api/v3/admin/presets.
type UIPresetsRepository interface {
	ListUIPresets(ctx context.Context, ownerUserID int64) ([]UIPresetRow, error)
	CreateUIPreset(ctx context.Context, ownerUserID int64, title, content, place string, now time.Time) (UIPresetRow, error)
	GetUIPreset(ctx context.Context, presetID, ownerUserID int64) (UIPresetRow, error)
	UpdateUIPreset(ctx context.Context, presetID, ownerUserID int64, title, content, place string, updatedAt time.Time) error
	DeleteUIPreset(ctx context.Context, presetID, ownerUserID int64) (deleted bool, err error)
}
