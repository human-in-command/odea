package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIPresetRow holds a persisted operator prompt preset.
type UIPresetRow struct {
	ID        int64
	Title     string
	Content   string
	Place     domain.PresetPlace
	CreatedAt time.Time
	UpdatedAt time.Time
}

// UIPresetsRepository persists operator prompt presets for /api/v3/admin/presets.
type UIPresetsRepository interface {
	ListUIPresets(ctx context.Context, ownerUserID int64) ([]UIPresetRow, error)
	CreateUIPreset(ctx context.Context, ownerUserID int64, title, content string, place domain.PresetPlace, now time.Time) (UIPresetRow, error)
	GetUIPreset(ctx context.Context, presetID, ownerUserID int64) (UIPresetRow, error)
	UpdateUIPreset(ctx context.Context, presetID, ownerUserID int64, title, content string, place domain.PresetPlace, updatedAt time.Time) error
	DeleteUIPreset(ctx context.Context, presetID, ownerUserID int64) (deleted bool, err error)
}
