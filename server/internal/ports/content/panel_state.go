package content

import (
	"time"

	"odea/server/internal/domain"
)

type PanelState struct {
	Block        domain.Block
	DeckArchived *time.Time
}
