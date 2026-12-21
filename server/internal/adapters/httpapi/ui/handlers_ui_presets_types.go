package ui

import "odea/server/internal/domain"

// Preset is one preset row, as returned by the preset endpoints.
type Preset struct {
	ID        int64              `json:"id"`
	Title     string             `json:"title"`
	Content   string             `json:"content"`
	Place     domain.PresetPlace `json:"place"`
	CreatedAt string             `json:"created_at"`
	UpdatedAt string             `json:"updated_at"`
}

// PresetsListResponse is the preset list answer; NextCursor is always null.
type PresetsListResponse struct {
	Items      []Preset `json:"items"`
	Total      int      `json:"total"`
	HasMore    bool     `json:"has_more"`
	NextCursor *string  `json:"next_cursor"`
}

// PresetDeleteResponse answers a preset deletion; deleted and removed both
// carry the id, as the former map did.
type PresetDeleteResponse struct {
	Deleted int64 `json:"deleted"`
	Removed int64 `json:"removed"`
	Ok      bool  `json:"ok"`
}
