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

func handleBase(handle string) string {
	base, _, _ := strings.Cut(strings.TrimSpace(handle), "#")
	return base
}

func NameOnly(handle string) string {
	if name, _, found := strings.Cut(handleBase(handle), "@"); found && name != "" {
		return name
	}
	return handle
}

func shownByPublicName(viewerUserID int64, a AgentIdentityRow) bool {
	return IsForeignOwner(viewerUserID, a.OwnerUserID) && !IsHumanAgentType(a.AgentType) &&
		!IsGatewayParticipant(a.AgentType, a.Machine, a.Handle)
}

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

func (rd *ReadModel) AgentNamerFor(ctx context.Context, viewerUserID int64, agentIDs ...int64) AgentNamer {
	rows, _ := rd.LookupAgentIdentities(ctx, viewerUserID, agentIDs, nil)
	return NamerFromRows(viewerUserID, rows)
}

func MaskedPtr(mask handleMask, handle *string) *string {
	if handle == nil || mask == nil {
		return handle
	}
	out := mask(*handle)
	return &out
}
