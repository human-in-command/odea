package httpapi

import (
	"context"
	"fmt"
)

func (rt *Router) ensureReconnectTable(ctx context.Context) error {
	if rt.deps.UI == nil {
		return fmt.Errorf("database pool not configured")
	}
	return rt.deps.UI.EnsureReconnectTable(ctx)
}
