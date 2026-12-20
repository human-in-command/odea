package httpapi

import (
	"context"
	"strings"
)

// handleMask is the name a viewer may read for a handle written as text (`name@machine`,
// with or without `#session`): an agent that belongs to someone else shows only its public
// name; any other text is returned unchanged.
type handleMask func(handle string) string

func noHandleMask(handle string) string { return handle }

// handleBase is the handle without its session code.
func handleBase(handle string) string {
	base, _, _ := strings.Cut(strings.TrimSpace(handle), "#")
	return base
}

// maskerOf (pure): the mask that replaces a handle (with or without its session code) by
// the public name given for its `name@machine`.
func maskerOf(publicNames map[string]string) handleMask {
	if len(publicNames) == 0 {
		return noHandleMask
	}
	return func(handle string) string {
		if public, ok := publicNames[handleBase(handle)]; ok {
			return public
		}
		return handle
	}
}

// handleMaskFor reads, among the given handles, those that name an agent that belongs to
// someone else, and builds the mask that shows them by their public name. A handle that
// also names one of the viewer's own agents, a human or a guest is left as it is.
func (rt *Router) handleMaskFor(ctx context.Context, viewerUserID int64, handles ...string) handleMask {
	if rt.deps.DB == nil || viewerUserID <= 0 {
		return noHandleMask
	}
	wanted := map[string]bool{}
	var list []string
	for _, h := range handles {
		base := handleBase(h)
		if base == "" || !strings.Contains(base, "@") || wanted[base] {
			continue
		}
		wanted[base] = true
		list = append(list, base)
	}
	if len(list) == 0 {
		return noHandleMask
	}
	rows, err := rt.deps.DB.Query(ctx, `
		SELECT a.id, a.name || '@' || m.name
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE a.name || '@' || m.name = ANY($1::text[])
	`, list)
	if err != nil {
		return noHandleMask
	}
	defer rows.Close()
	idsByHandle := map[string][]int64{}
	for rows.Next() {
		var id int64
		var handle string
		if rows.Scan(&id, &handle) == nil {
			idsByHandle[handle] = append(idsByHandle[handle], id)
		}
	}
	rows.Close()
	public := map[string]string{}
	for handle, ids := range idsByHandle {
		masked, all := "", true
		for _, id := range ids {
			m := rt.maskAgentHandleForViewer(ctx, viewerUserID, id, handle)
			if m == handle {
				all = false
				break
			}
			masked = m
		}
		if all && masked != "" {
			public[handle] = masked
		}
	}
	return maskerOf(public)
}

// maskedPtr: the masked text of an optional handle.
func maskedPtr(mask handleMask, handle *string) *string {
	if handle == nil || mask == nil {
		return handle
	}
	out := mask(*handle)
	return &out
}
