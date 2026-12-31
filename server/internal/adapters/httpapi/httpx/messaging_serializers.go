package httpx

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func ParticipantToJSON(p domain.ThreadParticipant) ParticipantJSON {
	return ParticipantToJSONForViewer(p, 0)
}

func ParticipantToJSONForViewer(p domain.ThreadParticipant, viewerUserID int64) ParticipantJSON {
	return ParticipantToJSONWithIdentity(p, viewerUserID, nil, nil)
}

func ParticipantToJSONWithIdentity(p domain.ThreadParticipant, viewerUserID int64, agentsMap map[int64]AgentIdentityRow, teamAvailRefs map[int64]string) ParticipantJSON {
	isForeign := IsForeignOwner(viewerUserID, p.OwnerUserID)
	isHuman := IsHumanAgentType(p.AgentType)
	isGuest := domain.IsGuestAgentType(p.AgentType)
	foreignMask := isForeign && !isHuman
	foreignAgent := foreignMask && !isGuest
	handleVal := PtrOf(p.Handle())
	refVal := PtrOf(p.Ref())
	machineVal := PtrOf(p.MachineName)
	sessCodeVal := NullableStrPtr(p.SessionCode)
	nameVal := p.AgentName
	var pubSrc string
	var ownerDisp *string
	if isForeign {
		machineVal = nil
	}
	if foreignMask {
		handleVal = nil
		sessCodeVal = nil
		if foreignAgent {
			refVal = PtrOf(PublicAgentRef(teamAvailRefs, p.AgentID))
			if ident, ok := agentsMap[p.AgentID]; ok {
				nameVal = ident.PublicNameForForeign()
				pubSrc = ident.PublicNameSourceForForeign()
				if ident.OwnerDisplayName != "" {
					v := ident.OwnerDisplayName
					ownerDisp = &v
				}
			} else {
				pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: p.AgentType})
				nameVal = pn.Name
				pubSrc = pn.Source
			}
		} else {
			if ident, ok := agentsMap[p.AgentID]; ok && ident.DisplayName != "" {
				nameVal = ident.DisplayName
			}
			refVal = PtrOf(nameVal)
		}
	}
	out := ParticipantJSON{
		ID:          p.ID,
		AgentID:     p.AgentID,
		SessionID:   p.SessionID,
		Handle:      handleVal,
		Ref:         refVal,
		SessionCode: sessCodeVal,
		SessionRole: NullableStrPtr(p.SessionRole),
		Name:        nameVal,
		Machine:     machineVal,
		AgentType:   p.AgentType,
		Role:        domain.ParticipantRole(p.Role),
		JoinedAt:    p.JoinedAt.UTC().Format(time.RFC3339Nano),
		ReadsFrom:   p.ReadsFrom,
	}
	if foreignMask {
		if foreignAgent {
			dn := nameVal
			out.DisplayName = &dn
			src := pubSrc
			out.PublicNameSource = &src
			out.OwnerDisplayName = ownerDisp
		}
		ext := true
		out.External = &ext
	}
	return out
}

func MessageToJSON(m domain.Message, actor domain.Actor) MessageJSON {
	return MessageToJSONForViewer(m, actor, nil, nil, "")
}

func MessageToJSONForViewer(m domain.Message, actor domain.Actor, agentsMap map[int64]AgentIdentityRow, sessMap map[int64]SessionRuntimeRow, threadTeamName string) MessageJSON {
	authorObj, externalMark, deletedBy := messageAuthorForViewer(m, actor, agentsMap, sessMap, threadTeamName)
	parsedOpts := CanonicalRawJSON(m.Options)
	msgContent := m.Content
	if m.Kind == domain.MessageKindSystem {
		msgContent = domain.SanitizeSystemText(m.Content, MasksForSystemMessage(m, nil, actor.UserID, agentsMap, sessMap))
	}
	maskedRx := MaskReactionsForViewer(m.Reactions, actor.UserID, agentsMap)
	out := MessageJSON{
		ID:               m.ID,
		ThreadID:         m.ThreadID,
		Kind:             domain.MessageKind(m.Kind),
		Author:           authorObj,
		AuthorAgent:      m.AuthorAgent,
		AuthorSession:    m.AuthorSession,
		Content:          msgContent,
		Summary:          NullableStrPtr(m.Summary),
		ReplyTo:          m.ReplyTo,
		ReplyToDefaulted: m.ReplyToDefaulted,
		Options:          parsedOpts,
		Recommended:      m.Recommended,
		Carrier:          m.Carrier,
		Files:            MessageFilesToJSON(m.Files),
		CreatedAt:        m.CreatedAt.UTC().Format(time.RFC3339Nano),
		Deleted:          m.DeletedAt != nil,
		DeletedAt:        NullableTimeStr(m.DeletedAt),
		DeletedBy:        NullableStrPtr(deletedBy),
		DeletedReason:    NullableStrPtr(m.DeletedReason),
		Hidden:           m.ArchivedAt != nil,
		HiddenAt:         NullableTimeStr(m.ArchivedAt),
		HiddenBy:         NullableStrPtr(MaskFromRows(actor.UserID, agentsMap)(m.ArchivedBy)),
		Reactions:        ReactionGroupsToJSON(domain.GroupReactions(maskedRx, actor)),
	}
	if externalMark != nil {
		out.External = externalMark
	}
	out.Request = messageRequestForViewer(m, actor, agentsMap, parsedOpts)
	return out
}

func messageAuthorForViewer(m domain.Message, actor domain.Actor, agentsMap map[int64]AgentIdentityRow, sessMap map[int64]SessionRuntimeRow, threadTeamName string) (MessageAuthor, *ExternalMarkJSON, string) {
	var authorObj MessageAuthor
	var externalMark *ExternalMarkJSON
	deletedBy := m.DeletedBy
	if m.AuthorAgent != nil {
		if ident, ok := agentsMap[*m.AuthorAgent]; ok {
			applyAuthorSessionIdentity(&ident, m, sessMap)
			authorObj = AgentIdentityToJSONForViewer(ident, actor.UserID)
			isForeign := IsForeignOwner(actor.UserID, ident.OwnerUserID)
			isGuest := IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle)
			if isForeign && deletedBy != "" {
				if !IsHumanAgentType(ident.AgentType) && !isGuest {
					deletedBy = ident.PublicNameForForeign()
				} else {
					deletedBy = MaskSignatureForViewer(deletedBy, false)
				}
			}
			if isForeign || isGuest {
				externalMark = messageExternalMark(ident, actor, threadTeamName)
			}
		} else {
			handle := m.AuthorHandle()
			authorName := m.AuthorName
			if m.AuthorDisplayName != "" {
				authorName = m.AuthorDisplayName
			}
			fallback := MessageAuthorFallbackJSON{
				Handle:      handle,
				Name:        authorName,
				Machine:     m.AuthorMachine,
				AgentType:   "",
				Repo:        "aucun",
				SessionID:   m.AuthorSession,
				SessionCode: NullableStrPtr(m.AuthorCode),
				SessionRole: nil,
			}
			if m.AuthorDisplayName != "" {
				dn := m.AuthorDisplayName
				fallback.DisplayName = &dn
			}
			authorObj = fallback
		}
	}
	return authorObj, externalMark, deletedBy
}

func applyAuthorSessionIdentity(ident *AgentIdentityRow, m domain.Message, sessMap map[int64]SessionRuntimeRow) {
	if m.AuthorSession != nil {
		ident.SessionID = m.AuthorSession
		if si, ok := sessMap[*m.AuthorSession]; ok {
			if si.Code != "" {
				c := si.Code
				ident.SessionCode = &c
			}
			if si.Role != "" {
				r := si.Role
				ident.SessionRole = &r
			}
		} else if m.AuthorCode != "" {
			c := m.AuthorCode
			ident.SessionCode = &c
		}
	} else if m.AuthorCode != "" {
		c := m.AuthorCode
		ident.SessionCode = &c
	}
}

func messageExternalMark(ident AgentIdentityRow, actor domain.Actor, threadTeamName string) *ExternalMarkJSON {
	var extName string
	if IsForeignOwner(actor.UserID, ident.OwnerUserID) && !IsHumanAgentType(ident.AgentType) && !IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		extName = ident.PublicNameForForeign()
	} else {
		extName = ident.DisplayName
		if extName == "" {
			extName = ident.Name
		}
	}
	return &ExternalMarkJSON{
		Name: extName,
		Team: NullableStrPtr(threadTeamName),
	}
}

func messageRequestForViewer(m domain.Message, actor domain.Actor, agentsMap map[int64]AgentIdentityRow, parsedOpts json.RawMessage) *MessageRequestJSON {
	if m.Kind != domain.MessageKindRequest {
		return nil
	}
	statuses := RequestStatusesToJSONForViewer(m.RequestStatuses, actor.UserID, agentsMap)
	openCount := 0
	statusLines := make([]string, 0, len(m.RequestStatuses))
	for i, rs := range m.RequestStatuses {
		st := rs.State()
		if rs.IsOpen() {
			openCount++
		}
		recipient := statuses[i].Recipient
		var resPtr *string
		if strings.TrimSpace(rs.Result) != "" {
			v := rs.Result
			resPtr = &v
		}
		statusLines = append(statusLines, FormatRequestStatusLine(recipient, st, rs.ETAMinutes, resPtr))
	}
	req := &MessageRequestJSON{
		Statuses:   statuses,
		Recipients: statuses,
		Open:       openCount,
		Text:       strings.Join(statusLines, "\n"),
	}
	if m.AnswerMode == apiv3.QuestionAnswerModeEach {
		req.AnswerMode = m.AnswerMode
	}
	req.Urgency, req.ExpiresAt, req.ExpiredAt = QuestionTimingJSON(m.Urgency, m.ExpiresAt, m.ExpiredAt)
	if parsedOpts != nil {
		req.Options = parsedOpts
	}
	if m.Recommended != nil {
		req.Recommended = m.Recommended
	}
	return req
}

func MessageFilesToJSON(list []domain.MessageFile) []apiv3.MessageFile {
	out := make([]apiv3.MessageFile, 0, len(list))
	for _, f := range list {
		out = append(out, apiv3.MessageFile{
			ID:          f.ID,
			Name:        f.Name,
			ContentType: f.ContentType,
			SizeBytes:   f.SizeBytes,
			Archived:    f.Archived,
		})
	}
	return out
}

func RequestStatusToJSONForViewer(rs domain.RequestStatus, viewerUserID int64, agentsMap map[int64]AgentIdentityRow) RequestStatusJSON {
	foreignAgent := false
	var ident AgentIdentityRow
	var hasIdent bool
	if agentsMap != nil {
		if idRow, ok := agentsMap[rs.AgentID]; ok {
			ident = idRow
			hasIdent = true
			foreignAgent = IsForeignOwner(viewerUserID, ident.OwnerUserID) && !IsHumanAgentType(ident.AgentType) && !IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle)
		}
	}
	recipient := rs.RecipientHandle()
	sessCodeVal := NullableStrPtr(rs.SessionCode)
	var refVal *string
	var pubSrc string
	var ownerDisp *string
	if foreignAgent {
		recipient = ident.PublicNameForForeign()
		sessCodeVal = nil
		if ref := ident.PublicRefForForeign(); ref != "" {
			refVal = &ref
		}
		pubSrc = ident.PublicNameSourceForForeign()
		if ident.OwnerDisplayName != "" {
			v := ident.OwnerDisplayName
			ownerDisp = &v
		}
	} else if recipient != "" && rs.SessionCode != "" {
		recipient += "#" + rs.SessionCode
	}
	var closedCause *domain.RequestClosedCause
	if rs.ClosedCause != "" {
		c := rs.ClosedCause
		closedCause = &c
	}
	out := RequestStatusJSON{
		ID:            rs.ID,
		MessageID:     rs.MessageID,
		AgentID:       rs.AgentID,
		SessionID:     rs.SessionID,
		SessionCode:   sessCodeVal,
		Recipient:     recipient,
		Line:          recipient,
		State:         domain.WelcomeRequestState(rs.State()),
		StartedAt:     NullableTimeStr(rs.StartedAt),
		ETAMinutes:    rs.ETAMinutes,
		DoneAt:        NullableTimeStr(rs.DoneAt),
		ClosedAt:      NullableTimeStr(rs.ClosedAt),
		ClosedCause:   closedCause,
		Result:        NullableStrPtr(rs.Result),
		AnswerOptions: rs.AnswerOptions,
		AnswerText:    rs.AnswerText,
		AnsweredAt:    NullableTimeStr(rs.AnsweredAt),
		LeftAt:        NullableTimeStr(rs.LeftAt),
	}
	if foreignAgent && hasIdent {
		out.Ref = refVal
		src := pubSrc
		out.PublicNameSource = &src
		out.OwnerDisplayName = ownerDisp
		ext := true
		out.External = &ext
	}
	return out
}

func RequestStatusesToJSONForViewer(list []domain.RequestStatus, viewerUserID int64, agentsMap map[int64]AgentIdentityRow) []RequestStatusJSON {
	out := make([]RequestStatusJSON, 0, len(list))
	for _, rs := range list {
		out = append(out, RequestStatusToJSONForViewer(rs, viewerUserID, agentsMap))
	}
	return out
}

func ReactionGroupsToJSON(groups []domain.ReactionGroup) []ReactionGroupJSON {
	out := make([]ReactionGroupJSON, 0, len(groups))
	for _, g := range groups {
		who := make([]ReactionWhoJSON, 0, len(g.Who))
		for _, w := range g.Who {
			who = append(who, ReactionWhoJSON{
				Name: w.Name,
				Me:   w.Me,
			})
		}
		if len(who) == 0 && len(g.Actors) > 0 {
			for _, a := range g.Actors {
				who = append(who, ReactionWhoJSON{
					Name: a,
					Me:   false,
				})
			}
		}
		out = append(out, ReactionGroupJSON{
			Emoji:  g.Emoji,
			Label:  ReactionLabelForEmoji(g.Emoji),
			Count:  g.Count,
			Actors: g.Actors,
			Who:    who,
			Mine:   g.Mine,
		})
	}
	return out
}

var reactionLabels = map[string]string{
	"👍":  "Agree",
	"❤️": "Love",
	"🎉":  "Well done",
	"👏":  "Bravo",
	"🙏":  "Thanks",
	"✅":  "Approved",
	"👀":  "Looking",
	"🤔":  "Thinking",
	"🚀":  "Go",
	"⚠️": "Warning",
	"😕":  "Unsure",
	"👎":  "Disagree",
	"😂":  "Laugh",
	"🤣":  "LOL",
	"😘":  "Kiss",
	"🔥":  "Fire",
	"🤯":  "Mind blown",
	"💡":  "Good idea",
	"💯":  "100%",
}

func ReactionLabelForEmoji(emoji string) string {
	if label, ok := reactionLabels[emoji]; ok {
		return label
	}
	return emoji
}

func FormatRequestStatusLine(recipient, state string, etaMin *int, result *string) string {
	line := recipient + ": " + state
	if etaMin != nil && *etaMin > 0 {
		line += fmt.Sprintf(" (ETA %dm)", *etaMin)
	}
	if result != nil && strings.TrimSpace(*result) != "" {
		line += " — " + strings.TrimSpace(*result)
	}
	return line
}
