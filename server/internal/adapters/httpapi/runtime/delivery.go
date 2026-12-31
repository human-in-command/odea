package runtime

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type connectorWaitResponseJSON struct {
	Sessions      []apiv3.ConnectorWaitSessionPage `json:"sessions"`
	Rejected      []apiv3.ConnectorWaitRejected    `json:"rejected"`
	Actions       []apiv3.Action                   `json:"actions"`
	Woken         bool                             `json:"woken"`
	ToReread      bool                             `json:"to_reread"`
	ServerTime    string                           `json:"server_time"`
	ServedVersion *string                          `json:"served_version,omitempty"`
}

func (h *handler) handleConnectorWait(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body connectorWaitBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	waitSec := body.Wait
	if waitSec == nil {
		waitSec = body.TimeoutS
	}
	waitDur := 25 * time.Second
	if waitSec != nil {
		if *waitSec < 0 || *waitSec > 55 {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Wait duration must be between 0 and 55 seconds.",
				"Specify a wait duration between 0 and 55.",
				apiv3.FieldProblem{Name: "wait", Problem: "must be between 0 and 55"},
			))
			return
		}
		waitDur = time.Duration(*waitSec * float64(time.Second))
	}
	_ = httpx.DisableWriteDeadline(w)

	sessionsIn := make([]runtimeapp.ConnectorWaitSessionInput, 0, len(body.Sessions))
	for _, s := range body.Sessions {
		listening := true
		if s.Listening != nil {
			listening = *s.Listening
		}
		sessionsIn = append(sessionsIn, runtimeapp.ConnectorWaitSessionInput{
			SessionID: s.SessionID,
			After:     s.After,
			Listening: listening,
			State:     s.State,
			Blocked:   s.Blocked,
		})
	}

	res, err := h.deps.Runtime.WaitConnectorDelivery(r.Context(), actor, runtimeapp.ConnectorDeliveryWaitInput{
		Wait:     waitDur,
		Limit:    body.Limit,
		Sessions: sessionsIn,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	sessionPages := make([]apiv3.ConnectorWaitSessionPage, 0, len(res.Sessions))
	for _, p := range res.Sessions {
		itemsJSON := make([]apiv3.DeliveryItem, 0, len(p.Items))
		for _, it := range p.Items {
			itemsJSON = append(itemsJSON, DeliveryItemToJSON(it))
		}
		sessionPages = append(sessionPages, apiv3.ConnectorWaitSessionPage{
			SessionID: p.SessionID,
			Items:     itemsJSON,
		})
	}
	rejectedJSON := make([]apiv3.ConnectorWaitRejected, 0, len(res.Rejected))
	for _, rej := range res.Rejected {
		entry := apiv3.ConnectorWaitRejected{
			SessionID: rej.SessionID,
			Code:      rej.Code,
			Cause:     rej.Cause,
		}
		if rej.Successor != nil {
			successor := *rej.Successor
			entry.Successor = &successor
		}
		rejectedJSON = append(rejectedJSON, entry)
	}
	actionsJSON := make([]apiv3.Action, 0, len(res.Actions))
	for _, a := range res.Actions {
		actionsJSON = append(actionsJSON, h.deps.BuildConnectorAction(r.Context(), a))
	}
	resp := connectorWaitResponseJSON{
		Sessions:   sessionPages,
		Rejected:   rejectedJSON,
		Actions:    actionsJSON,
		Woken:      res.Woken,
		ToReread:   res.ToReread,
		ServerTime: res.ServerTime.UTC().Format(time.RFC3339Nano),
	}
	if sv := h.deps.ServedVersionForMachine(actor.MachineName); sv != "" {
		resp.ServedVersion = &sv
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func deliveryAuthorRef(it domain.DeliveryItem) *string {
	if ref := domain.FormatPublicAgentRef(it.AuthorAgentID); ref != "" && !domain.IsHumanAgentType(it.AuthorType) && !domain.IsGuestAgentType(it.AuthorType) {
		return &ref
	}
	return nil
}

func deliveryBreadcrumbItem(it domain.DeliveryItem) apiv3.DeliveryItem {
	var from apiv3.DeliveryBreadcrumbFrom
	if it.AuthorExternal {
		from.Handle = httpx.OptNull[string]()
		external := true
		from.External = &external
		if it.AuthorPublicNameSource != "" {
			from.PublicNameSource = &it.AuthorPublicNameSource
		}
		if it.AuthorOwnerName != "" {
			from.OwnerDisplayName = &it.AuthorOwnerName
		}
		from.Ref = deliveryAuthorRef(it)
	} else if it.AuthorHandle != "" {
		from.Handle = httpx.OptValue(it.AuthorHandle)
	}
	if it.AuthorName != "" {
		from.Name = &it.AuthorName
		if it.AuthorExternal {
			from.DisplayName = &it.AuthorName
		}
	}
	bc := apiv3.DeliveryBreadcrumb{
		ID:        it.BreadcrumbID,
		Kind:      domain.BreadcrumbKind(it.BreadcrumbKind),
		Line:      it.Content,
		CreatedAt: it.CreatedAt.UTC().Format(time.RFC3339Nano),
		Thread: apiv3.DeliveryThreadRef{
			ID:      it.ThreadID,
			Subject: it.ThreadSubject,
		},
		From: from,
	}
	if it.AuthorExternal {
		external := true
		bc.External = &external
	}
	return apiv3.DeliveryItem{
		Kind:       domain.DeliveryItemKindBreadcrumb,
		Cursor:     it.Cursor,
		Breadcrumb: &bc,
	}
}

func deliveryAuthorForItem(it domain.DeliveryItem) *apiv3.DeliveryAuthor {
	if it.MessageKind == domain.MessageKindSystem || (it.AuthorHandle == "" && it.AuthorName == "") {
		return nil
	}
	a := &apiv3.DeliveryAuthor{
		Name:      it.AuthorName,
		AgentType: it.AuthorType,
	}
	if it.AuthorExternal {
		a.Handle = nil
		a.DisplayName = &it.AuthorName
		external := true
		a.External = &external
		if it.AuthorPublicNameSource != "" {
			a.PublicNameSource = &it.AuthorPublicNameSource
		}
		if it.AuthorOwnerName != "" {
			a.OwnerDisplayName = &it.AuthorOwnerName
		}
		a.Ref = deliveryAuthorRef(it)
	} else {
		handle := it.AuthorHandle
		a.Handle = &handle
		if it.AuthorRepo != "" {
			a.Repo = &it.AuthorRepo
		}
		if it.AuthorCode != "" {
			a.SessionCode = &it.AuthorCode
		}
	}
	if it.AuthorRole != "" {
		a.SessionRole = &it.AuthorRole
	}
	return a
}

func deliveryMessageItem(it domain.DeliveryItem) apiv3.DeliveryItem {
	msg := apiv3.DeliveryMessage{
		ID:        it.MessageID,
		Kind:      domain.MessageKind(it.MessageKind),
		Content:   it.Content,
		CreatedAt: it.CreatedAt.UTC().Format(time.RFC3339Nano),
		Thread: apiv3.DeliveryThreadRef{
			ID:      it.ThreadID,
			Subject: it.ThreadSubject,
		},
		Author: deliveryAuthorForItem(it),
	}
	if it.AuthorExternal {
		external := true
		msg.External = &external
	}
	if len(it.Files) > 0 {
		msg.Files = httpx.MessageFilesToJSON(it.Files)
	}
	if it.IsRequest {
		msg.Request = &apiv3.DeliveryRequest{
			ForMe:   it.RequestForMe,
			Targets: it.RequestTargets,
		}
	}
	if it.ReplyTo > 0 {
		replyTo := it.ReplyTo
		msg.ReplyTo = &replyTo
	}
	msg.ReplyToFile = httpx.ReplyFileToJSON(it.ReplyFile)
	if it.AnsweredRequest {
		answered := true
		msg.AnsweredRequest = &answered
	}
	if it.AnswerProgress != nil {
		msg.AnswerProgress = it.AnswerProgress
	}
	if it.CarriesAnswer {
		carries := true
		msg.CarriesAnswer = &carries
	}
	return apiv3.DeliveryItem{
		Kind:    domain.DeliveryItemKindMessage,
		Cursor:  it.Cursor,
		Message: &msg,
	}
}

func DeliveryItemToJSON(it domain.DeliveryItem) apiv3.DeliveryItem {
	if it.Kind == "breadcrumb" {
		return deliveryBreadcrumbItem(it)
	}
	return deliveryMessageItem(it)
}

func (h *handler) handleConnectorAcks(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body acksBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in := make([]runtimeapp.ConnectorAckInput, 0, len(body.Acks))
	for _, a := range body.Acks {
		in = append(in, runtimeapp.ConnectorAckInput{
			SessionID: a.SessionID,
			UpTo:      a.UpTo,
		})
	}
	results, err := h.deps.Runtime.AckConnectorDelivery(r.Context(), actor, in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	ack := make([]apiv3.ConnectorAckEntry, 0, len(results))
	for _, res := range results {
		entry := apiv3.ConnectorAckEntry{
			SessionID: res.SessionID,
			Taken:     res.Taken,
		}
		if res.Taken {
			cursor := res.Cursor
			entry.Cursor = &cursor
		} else {
			code := res.Code
			entry.Code = &code
			cause := res.Cause
			entry.Cause = &cause
		}
		ack = append(ack, entry)
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorAcksResponse{Acks: ack})
}

func (h *handler) handleConnectorClaimDelivery(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body claimDeliveryBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	claimed, err := h.deps.Runtime.ClaimSessionDelivery(r.Context(), actor, sessionID, body.Deliverer)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ClaimDeliveryResponse{
		OK:        true,
		SessionID: claimed.SessionID,
		Deliverer: domain.Deliverer(claimed.Deliverer),
		ClaimedAt: claimed.ClaimedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *handler) handleConnectorReleaseDelivery(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Runtime.ReleaseSessionDelivery(r.Context(), actor, sessionID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
