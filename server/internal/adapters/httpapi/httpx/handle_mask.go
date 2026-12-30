package httpx

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

// handleMask is the name a viewer may read for a handle written as text (`name@machine`,
// with or without `#session`).
type handleMask func(handle string) string

// AgentNamer is the name a viewer may read for an agent known by its id; `handle` is what
// the record says of it.
type AgentNamer func(agentID int64, handle string) string

// handleBase is the handle without its session code.
func handleBase(handle string) string {
	base, _, _ := strings.Cut(strings.TrimSpace(handle), "#")
	return base
}

// NameOnly is a handle with neither machine nor session: what shows when nothing says whose
// the agent is.
func NameOnly(handle string) string {
	if name, _, found := strings.Cut(handleBase(handle), "@"); found && name != "" {
		return name
	}
	return handle
}

// shownByPublicName: the viewer reads this agent by its public name only.
func shownByPublicName(viewerUserID int64, a AgentIdentityRow) bool {
	return IsForeignOwner(viewerUserID, a.OwnerUserID) && !IsHumanAgentType(a.AgentType) &&
		!IsGatewayParticipant(a.AgentType, a.Machine, a.Handle)
}

// NamerFromRows (pure): the agents of someone else show by their public name; an agent whose
// row is missing shows by its name alone.
func NamerFromRows(viewerUserID int64, rows map[int64]AgentIdentityRow) AgentNamer {
	return func(agentID int64, handle string) string {
		if agentID <= 0 {
			return handle
		}
		row, ok := rows[agentID]
		if !ok {
			return NameOnly(handle)
		}
		if shownByPublicName(viewerUserID, row) {
			return row.PublicNameForForeign()
		}
		return handle
	}
}

// MaskFromRows (pure): the same for a handle written as text, looked up among the agents
// already loaded for the page. A `name@machine` that none of them bears shows by its name
// alone; a text that is no handle is left as it is.
func MaskFromRows(viewerUserID int64, rows map[int64]AgentIdentityRow) handleMask {
	return func(handle string) string {
		base := handleBase(handle)
		if !strings.Contains(base, "@") {
			return handle
		}
		var public string
		for _, row := range rows {
			if row.Handle != base {
				continue
			}
			if !shownByPublicName(viewerUserID, row) {
				return handle
			}
			public = row.PublicNameForForeign()
		}
		if public == "" {
			return NameOnly(handle)
		}
		return public
	}
}

func (rd *ReadModel) ForeignTextMasks(ctx context.Context, viewerUserID int64, agentIDs []int64) map[int64]domain.AgentTextMask {
	masks := map[int64]domain.AgentTextMask{}
	if rd == nil || viewerUserID <= 0 || len(agentIDs) == 0 {
		return masks
	}
	rows, _ := rd.LookupAgentIdentities(ctx, viewerUserID, agentIDs, nil)
	for id, row := range rows {
		if shownByPublicName(viewerUserID, row) {
			masks[id] = domain.AgentLineMask(row.Handle, row.Name, "", row.PublicNameForForeign(), false)
		}
	}
	return masks
}

// AgentNamerFor loads the agents once and builds their namer.
func (rd *ReadModel) AgentNamerFor(ctx context.Context, viewerUserID int64, agentIDs ...int64) AgentNamer {
	rows, _ := rd.LookupAgentIdentities(ctx, viewerUserID, agentIDs, nil)
	return NamerFromRows(viewerUserID, rows)
}

// MaskedPtr: the masked text of an optional handle.
func MaskedPtr(mask handleMask, handle *string) *string {
	if handle == nil || mask == nil {
		return handle
	}
	out := mask(*handle)
	return &out
}
