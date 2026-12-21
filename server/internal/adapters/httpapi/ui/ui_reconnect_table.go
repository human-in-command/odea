package ui

import (
	"context"
	"fmt"
)

func (h *Handler) ensureReconnectTable(ctx context.Context) error {
	if h.deps.UI == nil {
		return fmt.Errorf("database pool not configured")
	}
	return h.deps.UI.EnsureReconnectTable(ctx)
}
