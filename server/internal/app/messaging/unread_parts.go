package messaging

import (
	"log/slog"

	"odea/server/internal/app/shared"
)

// UnreadParts records the secondary reads of one answer that failed, so the
// answer names them instead of passing an empty part off as an absence.
type UnreadParts = shared.UnreadParts

// NewUnreadParts builds an empty record; a nil logger means slog.Default().
func NewUnreadParts(logger *slog.Logger) *UnreadParts { return shared.NewUnreadParts(logger) }
