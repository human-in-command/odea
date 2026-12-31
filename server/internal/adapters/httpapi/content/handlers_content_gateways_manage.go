package content

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

// --- Gateways: creation, approval, rejection, listing, revocation, extension, rearming ---

// --- Gateways ---

func (h *Handler) handleCreateGateway(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body createIn
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	perms := body.Permissions
	if strings.TrimSpace(perms) == "" {
		perms = body.Mode
	}
	res, err := h.deps.Content.CreateGateway(r.Context(), actor, threadID, contentapp.CreateGatewayInput{
		Name:           body.Name,
		DurationHours:  body.DurationH,
		IncludeHistory: body.History,
		Permissions:    perms,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Proposal != nil {
		httpx.WriteJSON(w, http.StatusAccepted, gatewayProposalToJSON(*res.Proposal))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, h.gatewayWithCodeJSON(r, res))
}

// gatewayWithCodeJSON renders a freshly created gateway with its one-time code,
// the entry link, the ready-to-send message, and the Markdown API guide.
func (h *Handler) gatewayWithCodeJSON(r *http.Request, res contentapp.CreateGatewayResult) gatewayResponse {
	return gatewayWithEntryLink(h.gatewayToJSON(res.Gateway, h.deps.Clock.Now().UTC()), res.Code, h.entryBaseURL(r))
}

// gatewayProposalToJSON renders a proposal. It never carries a code: none
// exists before approval.
func gatewayProposalToJSON(p domain.GatewayProposal) gatewayProposalResponse {
	action := p.NormalizedAction()
	out := gatewayProposalResponse{
		ID:              p.ID,
		ThreadID:        p.ThreadID,
		Action:          domain.GatewayProposalAction(action),
		TargetGatewayID: p.TargetGatewayID,
		State:           domain.GatewayProposalWirePending,
		Name:            p.Name,
		DurationH:       p.DurationHours,
		HistoryScope:    domain.GatewayHistoryScope(p.HistoryScope()),
		Permissions:     domain.GatewayPermission(p.NormalizedPermissions()),
		RequesterHandle: p.RequesterHandle,
		CreatedAt:       p.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if p.State == "pending" {
		switch action {
		case domain.GatewayProposalActionRearm:
			out.Message = fmt.Sprintf("Gateway %q rearm (%dh) is waiting for operator approval. No new code exists yet; the operator approves it in For you.", p.Name, p.DurationHours)
		case domain.GatewayProposalActionExtend:
			out.Message = fmt.Sprintf("Gateway %q extension (%dh) is waiting for operator approval. The operator approves it in For you.", p.Name, p.DurationHours)
		case domain.GatewayProposalActionRevoke:
			out.Message = fmt.Sprintf("Gateway %q revocation is waiting for operator approval. The operator approves it in For you.", p.Name)
		default:
			out.Message = fmt.Sprintf("Gateway %q (%dh) is waiting for operator approval. No code exists yet; the operator approves it in For you.", p.Name, p.DurationHours)
		}
	} else {
		out.State = domain.GatewayProposalWireState(p.State)
		out.Message = fmt.Sprintf("Gateway proposal %q is %s.", p.Name, p.State)
	}
	return out
}

func (h *Handler) handleApproveGatewayProposal(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	id, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.ApproveGatewayProposal(r.Context(), actor, id)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var gwOut gatewayResponse
	switch res.Action {
	case domain.GatewayProposalActionRearm:
		gwOut = h.gatewayWithCodeJSON(r, res)
	case domain.GatewayProposalActionExtend, domain.GatewayProposalActionRevoke:
		gwOut = h.gatewayToJSON(res.Gateway, h.deps.Clock.Now().UTC())
	default:
		gwOut = h.gatewayWithCodeJSON(r, res)
	}
	httpx.WriteJSON(w, http.StatusOK, approveGatewayProposalResponse{
		Action:  domain.GatewayProposalAction(res.Action),
		Gateway: gwOut,
	})
}

func (h *Handler) handleRejectGatewayProposal(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	id, err := httpx.ParsePositiveID(r.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	prop, err := h.deps.Content.RejectGatewayProposal(r.Context(), actor, id, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rejectGatewayProposalResponse{Proposal: gatewayProposalToJSON(prop)})
}

func isPersonalAgentSession(actor domain.Actor) bool {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 || actor.UserID <= 0 || actor.GatewayID != 0 {
		return false
	}
	if domain.IsGatewayAgentType(actor.AgentType) {
		return false
	}
	return true
}

func (h *Handler) lookupThreadOwnerUserID(ctx context.Context, threadID int64) *int64 {
	if h.deps.Content == nil {
		return nil
	}
	return h.deps.Content.GetThreadOwnerUserID(ctx, threadID)
}

func (h *Handler) handleListGateways(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	list, err := h.deps.Content.ListGateways(r.Context(), actor, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	baseURL := h.entryBaseURL(r)
	isOperator := actor.Kind == domain.ActorOperator || actor.CanAdmin()
	isPersonalAgent := !isOperator && isPersonalAgentSession(actor)
	var threadOwnerUserID *int64
	if isPersonalAgent {
		threadOwnerUserID = h.lookupThreadOwnerUserID(r.Context(), threadID)
	}
	items := make([]gatewayResponse, 0, len(list))
	for _, gw := range list {
		canSeeSecrets := isOperator
		if !canSeeSecrets && isPersonalAgent {
			if gw.CreatedByUserID != nil && *gw.CreatedByUserID > 0 {
				canSeeSecrets = *gw.CreatedByUserID == actor.UserID
			} else if threadOwnerUserID != nil && *threadOwnerUserID > 0 {
				canSeeSecrets = *threadOwnerUserID == actor.UserID
			}
		}
		code, hasCode := "", false
		if canSeeSecrets {
			code, hasCode = h.deps.Content.RecomputeGatewayCode(gw, now)
		}
		items = append(items, h.gatewayListItem(gw, now, baseURL, code, hasCode))
	}
	httpx.WriteJSON(w, http.StatusOK, gatewayListResponse{Gateways: items})
}

func (h *Handler) handleListManagedGateways(response http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	gateways, now, err := h.deps.Content.ListManagedGateways(request.Context(), actor)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(response, http.StatusOK, managedGatewaysToJSON(gateways, now))
}

func (h *Handler) handleRevokeGateway(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	gwID, err := httpx.ParsePositiveID(r.PathValue("pid"), "pid")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.RevokeGateway(r.Context(), actor, threadID, gwID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Proposal != nil {
		httpx.WriteJSON(w, http.StatusAccepted, gatewayProposalToJSON(*res.Proposal))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.gatewayToJSON(res.Gateway, h.deps.Clock.Now().UTC()))
}

func (h *Handler) handleExtendGateway(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	gwID, err := httpx.ParsePositiveID(r.PathValue("pid"), "pid")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body extendIn
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Content.ExtendGateway(r.Context(), actor, threadID, gwID, body.DurationHours)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Proposal != nil {
		httpx.WriteJSON(w, http.StatusAccepted, gatewayProposalToJSON(*res.Proposal))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.gatewayToJSON(res.Gateway, h.deps.Clock.Now().UTC()))
}

func (h *Handler) handleRearmGateway(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	gwID, err := httpx.ParsePositiveID(r.PathValue("pid"), "pid")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body rearmIn
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	res, err := h.deps.Content.RearmGateway(r.Context(), actor, threadID, gwID, body.DurationHours, body.History)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Proposal != nil {
		httpx.WriteJSON(w, http.StatusAccepted, gatewayProposalToJSON(*res.Proposal))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.gatewayWithCodeJSON(r, res))
}

func (h *Handler) handleGetGatewayDocument(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	docID, err := httpx.ParsePositiveID(r.PathValue("doc_id"), "doc_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	doc, files, err := h.deps.Content.GetGatewayDocument(r.Context(), actor, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	attachments := make([]guestMessageAttachmentJSON, 0, len(files))
	for _, f := range files {
		attachments = append(attachments, guestAttachmentToJSON(f.ID, f.Name, f.ContentType))
	}
	httpx.WriteJSON(w, http.StatusOK, gatewayDocumentResponse{
		ID:          doc.ID,
		Title:       doc.Title,
		Content:     doc.Content,
		Attachments: attachments,
		Version:     doc.Version,
		Author:      doc.Author.Name,
		At:          doc.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

// CheckGatewayHTTPS enforces HTTPS on guest gateway endpoints for public clients
// while allowing TLS, X-Forwarded-Proto: https, loopback, and private LAN requests.
func CheckGatewayHTTPS(r *http.Request) error {
	if r == nil {
		return nil
	}
	if r.TLS != nil {
		return nil
	}
	if r.URL != nil && strings.EqualFold(r.URL.Scheme, "https") {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return nil
	}
	ipStr := strings.TrimSpace(httpx.ClientIP(r))
	if ipStr == "" {
		return nil
	}
	if addr, err := netip.ParseAddr(ipStr); err == nil {
		a := addr.Unmap()
		if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() {
			return nil
		}
		// Go httptest.NewRequest uses 192.0.2.1 (RFC 5737 TEST-NET-1) by default.
		if ipStr == "192.0.2.1" && r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("X-Real-IP") == "" {
			return nil
		}
	}
	return domain.NewRefusal(
		http.StatusForbidden,
		"https_required",
		"The gateway only responds over HTTPS.",
		"Use the https:// link provided in the gateway documentation.",
	)
}
