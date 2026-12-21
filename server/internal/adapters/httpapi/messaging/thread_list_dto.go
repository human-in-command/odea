package messaging

import (
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type threadListItemResponse = apiv3.ThreadListItem

type threadMandateResponse = apiv3.ThreadMandate

type threadMarkResponse = apiv3.ThreadMark

type threadNextWakeupResponse = apiv3.ThreadNextWakeup

type threadListParticipantResponse = apiv3.ThreadListParticipant

// threadListParticipantToJSON renders one participant for the viewer: a
// foreign owner's machine and repo are hidden, and a foreign agent shows only
// its public name. handle is the participant's resolved handle; si is the
// runtime row of its session, nil when it has none.
func threadListParticipantToJSON(viewerUserID int64, p domain.ThreadParticipant, handle string, ident httpx.AgentIdentityRow, si *httpx.SessionRuntimeRow, messages int) threadListParticipantResponse {
	repo := ident.Repo
	if repo == "" {
		repo = "aucun"
	}
	var sCode, sRole, presVal, presNote, presAt *string
	if si != nil {
		sCode = httpx.NullableStrPtr(si.Code)
		sRole = httpx.NullableStrPtr(si.Role)
		if si.Presence != nil {
			presVal = httpx.NullableStrPtr(si.Presence.Presence)
			presNote = httpx.NullableStrPtr(si.Presence.PresenceNote)
			presAt = httpx.NullableTimeStr(si.Presence.PresenceAt)
		}
	}
	partOwnerID := ident.OwnerUserID
	if partOwnerID == 0 {
		partOwnerID = p.OwnerUserID
	}
	isForeign := httpx.IsForeignOwner(viewerUserID, partOwnerID)
	foreignAgent := isForeign && !httpx.IsHumanAgentType(p.AgentType) && !httpx.IsHumanAgentType(ident.AgentType)
	partName := p.AgentName
	if ident.Name != "" {
		partName = ident.Name
	}
	handleVal, machineVal, repoVal := &handle, &p.MachineName, &repo
	if isForeign {
		machineVal, repoVal = nil, nil
	}
	if foreignAgent {
		handleVal, sCode, presNote = nil, nil, nil
		partName = ident.PublicNameForForeign()
	}
	item := threadListParticipantResponse{
		AgentType:    httpx.FormatAgentTypeV3(p.AgentType),
		Handle:       handleVal,
		Machine:      machineVal,
		Messages:     messages,
		Name:         partName,
		Presence:     presVal,
		PresenceAt:   presAt,
		PresenceNote: presNote,
		Repo:         repoVal,
		Role:         p.Role,
		SessionCode:  sCode,
		SessionID:    p.SessionID,
		SessionRole:  sRole,
	}
	if foreignAgent {
		item.DisplayName = &partName
		item.PublicNameSource = httpx.PtrOf(ident.PublicNameSourceForForeign())
		item.OwnerDisplayName = ident.OwnerDisplayName
		item.Ref = ident.PublicRefForForeign()
		item.External = true
	}
	if !foreignAgent && si != nil {
		setOwnedSessionQuadruplet(&item, si.ToolAccountID, si.Provider, si.AccountLabel, si.Model)
	}
	return item
}

// setOwnedSessionQuadruplet adds the account of an own session: a blank value
// stays absent.
func setOwnedSessionQuadruplet(p *threadListParticipantResponse, toolAccountID *int64, provider, accountLabel string, model *string) {
	if toolAccountID != nil && *toolAccountID > 0 {
		p.ToolAccountID = httpx.PtrOf(*toolAccountID)
	}
	p.Provider = strings.TrimSpace(provider)
	p.AccountLabel = strings.TrimSpace(accountLabel)
	if model != nil {
		p.Model = strings.TrimSpace(*model)
	}
}

// threadMarkToJSON renders the viewer's pin or mark on a thread.
func threadMarkToJSON(kind string, note *string, pinnedAt time.Time) *threadMarkResponse {
	return &threadMarkResponse{Kind: domain.ThreadMarkKind(kind), Note: note, Since: pinnedAt.UTC().Format(time.RFC3339Nano)}
}

var NullableMessageKindPtr = httpx.NullableMessageKindPtr
