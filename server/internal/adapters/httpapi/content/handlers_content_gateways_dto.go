package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type gatewayResponse = apiv3.GatewayResponse

func (h *Handler) gatewayToJSON(gw domain.GatewayRecord, now time.Time) gatewayResponse {
	return gatewayResponse{
		ID:           gw.ID,
		ThreadID:     gw.ThreadID,
		Name:         gw.Name,
		State:        gw.State(now),
		Listening:    h.IsGuestListening(gw.ID),
		HistoryScope: domain.GatewayHistoryScope(gw.HistoryScope()),
		Permissions:  domain.GatewayPermission(gw.NormalizedPermissions()),
		ReadUpTo:     gw.ReadUpTo,
		CreatedBy:    gw.CreatedBy,
		CreatedAt:    gw.CreatedAt.UTC().Format(time.RFC3339Nano),
		ExpiresOn:    gw.ExpiresAt.UTC().Format(time.RFC3339Nano),
		ActivatedAt:  httpx.TimeTextOrNil(gw.ActivatedAt),
		SeenOn:       httpx.TimeTextOrNil(gw.LastSeenAt),
		RevokedOn:    httpx.TimeTextOrNil(gw.RevokedAt),
		RevokedBy:    httpx.TextOrNil(gw.RevokedByUser),
	}
}

// gatewayWithEntryLink adds the one-time code, the entry link, the ready-to-send
// message, and the Markdown API guide.
func gatewayWithEntryLink(g gatewayResponse, code, baseURL string) gatewayResponse {
	link := baseURL + "/guest#" + code
	docLink := baseURL + "/gateway/doc"
	g.Code = apiv3.OptValue(code)
	g.Link = apiv3.OptValue(link)
	g.ToSend = apiv3.OptValue(fmt.Sprintf("%s\nCode: %s\nAgent guide: %s", link, code, docLink))
	g.DocLink = apiv3.OptValue(docLink)
	g.Doc = apiv3.OptValue(renderGatewayDocMarkdown(baseURL))
	return g
}

// gatewayWithHiddenEntryLink marks the code, the link and the guide as null, for a
// reader who may not see the secrets, and keeps the guide location.
func gatewayWithHiddenEntryLink(g gatewayResponse, baseURL string) gatewayResponse {
	g.Code = apiv3.OptNull[string]()
	g.Link = apiv3.OptNull[string]()
	g.Doc = apiv3.OptNull[string]()
	g.ToSend = apiv3.OptNull[string]()
	g.DocLink = apiv3.OptValue(baseURL + "/gateway/doc")
	return g
}

// gatewayListItem renders a gateway row: with its entry link when the
// reader may see the code and it can be recomputed, else with the secrets hidden.
func (h *Handler) gatewayListItem(gw domain.GatewayRecord, now time.Time, baseURL, code string, hasCode bool) gatewayResponse {
	item := h.gatewayToJSON(gw, now)
	if hasCode {
		return gatewayWithEntryLink(item, code, baseURL)
	}
	return gatewayWithHiddenEntryLink(item, baseURL)
}

type gatewayListResponse = apiv3.GatewayListResponse

type gatewayProposalResponse = apiv3.GatewayProposalResponse

type managedGatewayResponse struct {
	ID            int64                    `json:"id"`
	Name          string                   `json:"name"`
	ThreadID      int64                    `json:"thread_id"`
	ThreadSubject string                   `json:"thread_subject"`
	Permissions   domain.GatewayPermission `json:"permissions"`
	State         domain.GatewayState      `json:"state"`
	ExpiresOn     string                   `json:"expires_on"`
	SeenOn        *string                  `json:"seen_on"`
}

type managedGatewayListResponse struct {
	Gateways []managedGatewayResponse `json:"gateways"`
}

func managedGatewaysToJSON(gateways []domain.ManagedGateway, now time.Time) managedGatewayListResponse {
	items := make([]managedGatewayResponse, 0, len(gateways))
	for _, gw := range gateways {
		items = append(items, managedGatewayResponse{
			ID:            gw.ID,
			Name:          gw.Name,
			ThreadID:      gw.ThreadID,
			ThreadSubject: gw.ThreadSubject,
			Permissions:   domain.GatewayPermission(gw.NormalizedPermissions()),
			State:         gw.State(now),
			ExpiresOn:     gw.ExpiresAt.UTC().Format(time.RFC3339Nano),
			SeenOn:        httpx.TimeTextOrNil(gw.LastSeenAt),
		})
	}
	return managedGatewayListResponse{Gateways: items}
}

// approveGatewayProposalResponse is returned when approving a gateway proposal.
// Both fields are always present.
type approveGatewayProposalResponse struct {
	Action  domain.GatewayProposalAction `json:"action"`
	Gateway gatewayResponse              `json:"gateway"`
}

// rejectGatewayProposalResponse is returned when rejecting a gateway proposal.
// proposal is always present.
type rejectGatewayProposalResponse struct {
	Proposal gatewayProposalResponse `json:"proposal"`
}

// gatewayDocumentResponse is returned by GET /api/v3/gateway/documents/{doc_id}.
// All fields are always present.
type gatewayDocumentResponse struct {
	At          string                       `json:"at"`
	Attachments []guestMessageAttachmentJSON `json:"attachments"`
	Author      string                       `json:"author"`
	Content     string                       `json:"content"`
	ID          int64                        `json:"id"`
	Title       string                       `json:"title"`
	Version     int                          `json:"version"`
}

type guestMessageMeta struct {
	author  string
	kind    string
	event   *string
	evtData []byte
}

func (h *Handler) enrichGuestViewJSON(ctx context.Context, v contentapp.GuestView) guestViewResponse {
	out := guestViewToJSON(v)
	if len(v.Messages) == 0 {
		return out
	}
	mids := make([]int64, 0, len(v.Messages))
	for _, m := range v.Messages {
		mids = append(mids, m.ID)
	}
	rows, err := h.deps.ListGuestMessageMeta(ctx, mids)
	if err != nil || len(rows) == 0 {
		return out
	}
	applyGuestMessageMeta(&out, parseGuestMessageMeta(rows))
	return out
}

// applyGuestMessageMeta overlays the stored author, kind and
// gateway access step on each message that has a metadata row.
func applyGuestMessageMeta(view *guestViewResponse, metaMap map[int64]guestMessageMeta) {
	for i := range view.Messages {
		m := &view.Messages[i]
		gm, exists := metaMap[m.ID]
		if !exists {
			continue
		}
		if gm.author != "" {
			m.Author = gm.author
		}
		m.Kind = domain.GuestMessageAuthorKind(gm.kind)
		if gm.event != nil {
			m.Access = GuestGatewayAccess(*gm.event, gm.evtData)
		}
	}
}

func parseGuestMessageMeta(rows []GuestMessageMetaRow) map[int64]guestMessageMeta {
	metaMap := make(map[int64]guestMessageMeta, len(rows))
	for _, row := range rows {
		gm := guestMessageMeta{event: row.Event}
		gm.evtData = row.EventData
		switch {
		case row.Kind == "system":
			gm.kind = "system"
			gm.author = "Odea"
		case httpx.IsHumanAgentType(row.AgentType):
			gm.kind = "human"
			if row.AgentName != "" {
				first, size := utf8.DecodeRuneInString(row.AgentName)
				gm.author = strings.ToUpper(string(first)) + row.AgentName[size:]
			} else {
				gm.author = row.UserDisplayName
			}
		case row.AgentType == "guest":
			// The view already carries the name the guest may read.
			gm.kind = "guest"
		default:
			// The view already carries the name the guest may read.
			gm.kind = "agent"
		}
		metaMap[row.ID] = gm
	}
	return metaMap
}

// GuestGatewayAccess reads the access step off a gateway event, or returns nil
// when the event was not raised by a gateway. The event is read once, by the
// domain decoder, whatever shape the row was stored in.
func GuestGatewayAccess(event string, raw []byte) *GuestAccessResponse {
	if len(raw) == 0 {
		return nil
	}
	decoded, err := domain.DecodeThreadEvent(event, raw, "", "")
	if err != nil && !errors.Is(err, domain.ErrIncompleteEvent) {
		return nil
	}
	var actor domain.EventActor
	var gw *domain.GatewayEventDetail
	switch ev := decoded.(type) {
	case domain.InvitedEvent:
		if ev.Cause == domain.InviteCauseGateway {
			actor, gw = ev.Actor, ev.Gateway
		}
	case domain.JoinedEvent:
		if ev.Cause == domain.JoinCauseGateway {
			actor, gw = ev.Actor, ev.Gateway
		}
	case domain.RemovedEvent:
		if ev.Cause == domain.RemoveCauseGateway {
			actor, gw = ev.Actor, ev.Gateway
		}
	}
	if gw == nil {
		return nil
	}
	var expiresOn json.RawMessage
	if gw.Deadline != "" {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if enc.Encode(gw.Deadline) == nil {
			expiresOn = bytes.TrimRight(buf.Bytes(), "\n")
		}
	}
	return &GuestAccessResponse{Step: string(gw.Step), By: actor.Name, ExpiresOn: expiresOn}
}
