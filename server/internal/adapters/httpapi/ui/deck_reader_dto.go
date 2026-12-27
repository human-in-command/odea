package ui

import "odea/server/internal/domain"

type DeckReaderJSON struct {
	State     domain.DeckReaderState `json:"state"`
	Remaining int                    `json:"remaining"`
	Unread    bool                   `json:"unread"`
}
