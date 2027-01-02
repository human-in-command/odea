package messaging

import (
	"encoding/json"
	"strconv"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (d *messagesPageData) item(actor domain.Actor, m domain.Message, sessionRefs map[string]string, reactionsMap map[string][]httpx.ReactionGroupJSON) messageItemResponse {
	ex := d.extras[m.ID]
	if ex.deletedAt != nil {
		ex.evidence = nil
		ex.secretLike = nil
		ex.options = nil
		ex.recommended = nil
		ex.confidences = nil
		ex.stakes = ""
	}
	if ex.evidence == nil {
		ex.evidence = []messageEvidenceJSON{}
	}
	if ex.secretLike == nil {
		ex.secretLike = []string{}
	}
	author, external, deletedBy := d.author(actor, m, ex)

	item := messageItemResponse{
		Author:           author,
		Automatic:        domain.AutomaticField(actor, ex.automatic),
		Confidences:      ex.confidences,
		Stakes:           ex.stakes,
		Carrier:          m.Carrier,
		Content:          m.Content,
		CreatedAt:        m.CreatedAt.UTC().Format(time.RFC3339Nano),
		Deleted:          ex.deletedAt != nil,
		DeletedAt:        httpx.NullableTimeStr(ex.deletedAt),
		DeletedBy:        deletedBy,
		DeletedReason:    ex.deletedReason,
		Evidence:         ex.evidence,
		External:         external,
		For:              d.addressee(actor, ex),
		Hidden:           ex.hiddenAt != nil,
		HiddenAt:         httpx.NullableTimeStr(ex.hiddenAt),
		HiddenBy:         httpx.MaskedPtr(httpx.MaskFromRows(actor.UserID, d.agentsMap), ex.hiddenBy),
		ID:               m.ID,
		Kind:             domain.MessageKind(m.Kind),
		Options:          ex.options,
		Recommended:      ex.recommended,
		RemovedAt:        httpx.NullableTimeStr(ex.withdrawnAt),
		ReplyTo:          m.ReplyTo,
		ReplyToDefaulted: ex.replyToDefaulted,
		Request:          d.requestPart(actor, m, ex),
		SecretLike:       ex.secretLike,
		Summary:          httpx.NullableStrPtr(m.Summary),
		ThreadID:         m.ThreadID,
		WithdrawnAt:      httpx.NullableTimeStr(ex.withdrawnAt),
	}
	if secObj, ok := d.secretsByMsg[m.ID]; ok {
		item.Secret = &secObj
	}
	if f, ok := d.replyFilesByMsg[m.ID]; ok {
		item.ReplyToFile = httpx.ReplyFileToJSON(&f)
	}
	d.applyEvent(actor, m, ex, &item, sessionRefs)
	if ex.display != nil && *ex.display != "" {
		item.Display = domain.MessageDisplay(*ex.display)
	}
	if dlv, ok := d.delivery[strconv.FormatInt(m.ID, 10)]; ok {
		item.Delivery = &dlv
	}
	if attObj, ok := d.attachmentsByMsg[m.ID]; ok {
		item.Attachment = &attObj
	}
	item.Files = []messageFileResponse{}
	if files := d.filesByMsg[m.ID]; len(files) > 0 {
		item.Files = files
	}
	item.Reactions = []httpx.ReactionGroupJSON{}
	if len(m.Reactions) > 0 {
		maskedRx := httpx.MaskReactionsForViewer(m.Reactions, actor.UserID, d.agentsMap)
		item.Reactions = httpx.ReactionGroupsToJSON(domain.GroupReactions(maskedRx, actor))
		reactionsMap[strconv.FormatInt(m.ID, 10)] = item.Reactions
	}
	return item
}

// Marks a message of a foreign agent or a guest as external, and masks who deleted it when the
// author is foreign.
func (d *messagesPageData) author(actor domain.Actor, m domain.Message, ex messageExtra) (author *httpx.AgentIdentityResponse, external *messageExternalResponse, deletedBy *string) {
	deletedBy = ex.deletedBy
	if m.AuthorAgent == nil {
		return nil, nil, deletedBy
	}
	ident := d.agentsMap[*m.AuthorAgent]
	if ident.Handle == "" {
		ident = httpx.AgentIdentityRow{
			Handle:    m.AuthorHandle(),
			Name:      m.AuthorName,
			Machine:   m.AuthorMachine,
			AgentType: "",
			Repo:      "aucun",
		}
	}
	httpx.ApplySessionRuntimeToIdent(&ident, m.AuthorSession, d.sessMap)
	author = httpx.AgentIdentityToJSONForViewer(ident, actor.UserID)
	isForeign := httpx.IsForeignOwner(actor.UserID, ident.OwnerUserID)
	isGuest := httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle)
	foreignAgent := isForeign && !httpx.IsHumanAgentType(ident.AgentType) && !isGuest
	if isForeign && deletedBy != nil {
		var masked string
		if foreignAgent {
			masked = ident.PublicNameForForeign()
		} else {
			masked = httpx.MaskSignatureForViewer(*deletedBy, false)
		}
		deletedBy = &masked
	}
	if isForeign || isGuest {
		extName := ident.DisplayName
		if foreignAgent {
			extName = ident.PublicNameForForeign()
		} else if extName == "" {
			extName = ident.Name
		}
		external = &messageExternalResponse{Name: extName, Team: httpx.NullableStrPtr(d.threadTeamName)}
	}
	return author, external, deletedBy
}

func (d *messagesPageData) addressee(actor domain.Actor, ex messageExtra) *httpx.AgentIdentityResponse {
	if ex.forAgent == nil || *ex.forAgent <= 0 {
		return nil
	}
	ident, ok := d.agentsMap[*ex.forAgent]
	if !ok {
		return nil
	}
	httpx.ApplySessionRuntimeToIdent(&ident, ex.forSession, d.sessMap)
	return httpx.AgentIdentityToJSONForViewer(ident, actor.UserID)
}

func (d *messagesPageData) requestPart(actor domain.Actor, m domain.Message, ex messageExtra) *messageRequestResponse {
	if m.Kind != domain.MessageKindRequest {
		return nil
	}
	statuses := httpx.RequestStatusesToJSONForViewer(m.RequestStatuses, actor.UserID, d.agentsMap)
	req := &messageRequestResponse{Recipients: statuses, Statuses: statuses}
	if ex.answerMode != "" {
		req.AnswerMode = ex.answerMode
	} else if m.AnswerMode != "" {
		req.AnswerMode = m.AnswerMode
	}
	req.Urgency, req.ExpiresAt, req.ExpiredAt = httpx.QuestionTimingJSON(ex.urgency, ex.expiresAt, ex.expiredAt)
	if state := d.answerStates[m.ID]; state != nil {
		req.AnswerState = state
	}
	if ex.options != nil {
		req.Options = ex.options
	}
	if ex.recommended != nil {
		req.Recommended = ex.recommended
	}
	if ann, ok := d.announcementsByMsg[m.ID]; ok {
		req.Announcement = &ann
	}
	if origin, ok := d.requestOrigins[m.ID]; ok {
		req.StructureOrigin = &apiv3.StructureOrigin{
			CrewID:      origin.CrewID,
			StructureID: origin.StructureID,
			Version:     origin.Version,
			Kind:        apiv3.StructureOriginKind(origin.Kind),
			Key:         origin.Key,
			Constraint:  apiv3.StructureOriginConstraint(origin.Constraint),
		}
	}
	return req
}

func messageRawEventData(m domain.Message, ex messageExtra) json.RawMessage {
	raw := ex.eventData
	if raw == nil && len(m.EventData) > 0 {
		raw = httpx.CanonicalRawJSON(m.EventData)
	}
	return raw
}

func (d *messagesPageData) applyEvent(actor domain.Actor, m domain.Message, ex messageExtra, item *messageItemResponse, sessionRefs map[string]string) {
	raw := messageRawEventData(m, ex)
	if m.Kind != domain.MessageKindSystem {
		if m.Event != "" {
			item.Event = domain.MessageEvent(m.Event)
		}
		if raw != nil {
			item.EventData = httpx.ServedEventData(raw)
		}
		return
	}
	masks := httpx.MasksForSystemMessage(m, ex.eventDataRaw, actor.UserID, d.agentsMap, d.sessMap)
	item.Content = domain.SanitizeSystemText(m.Content, masks)
	if m.Event == "" {
		if raw != nil {
			item.EventData = httpx.ServedEventData(raw)
		}
		return
	}
	var rawMap any
	if raw != nil {
		_ = json.Unmarshal(raw, &rawMap)
	}
	normEvent, normData := httpx.NormalizeSystemEvent(m.Event, rawMap, item.Content, d.causedByHandle(actor, m))
	if normEvent == "" {
		return
	}
	item.Event = domain.MessageEvent(normEvent)
	if normData != nil {
		if normEvent == string(domain.EventKindWake) {
			if !d.showWakeSeats {
				delete(normData, "seats")
				delete(normData, "empty_seats")
			} else {
				item.Content = enrichEmptyWakeContent(item.Content, normData)
			}
		}
		data := sanitizeSystemEventDataWithMasks(normData, masks)
		item.EventData = httpx.ServedEventData(httpx.RawJSONOrNull(data))
		domain.AddSessionRefs(sessionRefs, data)
	}
}

func enrichEmptyWakeContent(content string, normData httpx.EventData) string {
	if what, _ := normData["what"].(string); what != string(domain.WakeWhatOccurrence) {
		return content
	}
	if emptySeats := extractWakeSeatKeys(normData["empty_seats"]); len(emptySeats) > 0 {
		return domain.FormatWakeEmptySeatsNote(content, emptySeats)
	}
	deliv, ok := normData["delivered_to"].(float64)
	if !ok || deliv != 0 {
		return content
	}
	return domain.FormatWakeEmptySeatsNote(content, extractWakeSeatKeys(normData["seats"]))
}

func extractWakeSeatKeys(raw any) []domain.SeatKey {
	rawSeats, _ := raw.([]any)
	if len(rawSeats) == 0 {
		return nil
	}
	seats := make([]domain.SeatKey, 0, len(rawSeats))
	for _, entry := range rawSeats {
		if key, ok := entry.(string); ok && key != "" {
			seats = append(seats, domain.SeatKey(key))
		}
	}
	return seats
}

func (d *messagesPageData) causedByHandle(actor domain.Actor, m domain.Message) string {
	if m.CausedByAgent == nil {
		return ""
	}
	ident, ok := d.agentsMap[*m.CausedByAgent]
	if !ok || ident.Handle == "" {
		return ""
	}
	foreignCauser := httpx.IsForeignOwner(actor.UserID, ident.OwnerUserID) && !httpx.IsHumanAgentType(ident.AgentType)
	baseHandle := ident.Handle
	if foreignCauser {
		baseHandle = ident.PublicNameForForeign()
	}
	if m.CausedBySession == nil {
		return baseHandle
	}
	si, ok := d.sessMap[*m.CausedBySession]
	switch {
	case !ok:
		return baseHandle
	case si.Role != "":
		return baseHandle + " « " + si.Role + " »"
	case si.Code != "" && !foreignCauser:
		return baseHandle + "#" + si.Code
	}
	return baseHandle
}
