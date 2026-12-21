package httpapi

import (
	"net/http"
	messagingapp "odea/server/internal/app/messaging"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	interfaceHeaderName  = "X-Odea-Interface"
	interfaceHeaderValue = "1"
)

func requireInterfaceHeader(r *http.Request) error {
	if strings.TrimSpace(r.Header.Get(interfaceHeaderName)) != interfaceHeaderValue {
		return domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"This route requires the X-Odea-Interface: 1 header.",
			"Send the request from the web interface.",
		)
	}
	return nil
}

type invitationPreviewJSON struct {
	Organization string  `json:"organization"`
	Role         string  `json:"role"`
	Email        *string `json:"email"`
	DisplayName  *string `json:"display_name"`
}

type invitationAcceptUserJSON struct {
	ID          int64  `json:"id"`
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

type invitationAcceptOrganizationJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type invitationAcceptJSON struct {
	User          invitationAcceptUserJSON         `json:"user"`
	NewUser       bool                             `json:"new_user"`
	Organization  invitationAcceptOrganizationJSON `json:"organization"`
	Authenticated *bool                            `json:"authenticated,omitempty"`
	ExpiresInS    *int                             `json:"expires_in_s,omitempty"`
}

type pendingInviteDecidedJSON struct {
	OK          bool                      `json:"ok"`
	InviteID    int64                     `json:"invite_id"`
	ThreadID    int64                     `json:"thread_id"`
	State       domain.PendingInviteState `json:"state"`
	Action      string                    `json:"action"`
	Direction   string                    `json:"direction"`
	Participant *httpx.ParticipantJSON    `json:"participant,omitempty"`
}

func (rt *Router) handleUIPreviewInvitation(w http.ResponseWriter, r *http.Request) {
	if err := requireInterfaceHeader(r); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.UI.PreviewInvitation(r.Context(), body.Code)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, invitationPreviewJSON{
		Organization: res.OrganizationName,
		Role:         res.Role,
		Email:        res.Email,
		DisplayName:  res.DisplayName,
	})
}

func (rt *Router) handleUIAcceptInvitation(w http.ResponseWriter, r *http.Request) {
	if err := requireInterfaceHeader(r); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	var body struct {
		Code          string  `json:"code"`
		AsCurrentUser bool    `json:"as_current_user"`
		Login         *string `json:"login"`
		DisplayName   *string `json:"display_name"`
		Email         *string `json:"email"`
		PersonalCode  *string `json:"personal_code"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	var currentUserID int64
	if body.AsCurrentUser {
		actor, _ := httpx.ActorFromContext(r.Context())
		if !actor.IsAuthenticated() && rt.deps.Auth != nil {
			if resolved, rErr := rt.deps.Auth.ResolveActor(r.Context(), extractCredentials(r)); rErr == nil {
				actor = resolved
			}
		}
		if actor.IsAuthenticated() && actor.Kind == domain.ActorOperator && actor.UserID > 0 {
			currentUserID = actor.UserID
		}
	}

	res, err := rt.deps.UI.AcceptInvitation(r.Context(), uiapp.UIAcceptInvitationInput{
		Code:          body.Code,
		AsCurrentUser: body.AsCurrentUser,
		CurrentUserID: currentUserID,
		Login:         body.Login,
		DisplayName:   body.DisplayName,
		Email:         body.Email,
		PersonalCode:  body.PersonalCode,
		IsHTTPS:       httpx.IsHTTPSRequest(r),
		ClientIP:      httpx.ClientIP(r),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	resp := invitationAcceptJSON{
		User: invitationAcceptUserJSON{
			ID:          res.UserID,
			Login:       res.Login,
			DisplayName: res.DisplayName,
			Email:       res.Email,
		},
		NewUser: res.NewUser,
		Organization: invitationAcceptOrganizationJSON{
			ID:   res.OrganizationID,
			Name: res.OrganizationName,
			Role: res.Role,
		},
	}
	if res.NewUser {
		httpx.SetInterfaceCookie(w, res.RawSessionToken, res.SessionExpiresAt)
		authenticated := true
		resp.Authenticated = &authenticated
		expiresInS := res.SessionTTLSeconds
		resp.ExpiresInS = &expiresInS
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (rt *Router) handleUIDecidePendingInvite(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only the human owner of the agent can decide a pending invitation.",
			"Sign in to the web interface as the agent owner to approve or refuse.",
		))
		return
	}
	inviteID, err := httpx.ParsePositiveID(r.PathValue("invite_id"), "invite_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Action    string `json:"action"`
		Direction string `json:"direction"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	res, err := rt.deps.Messaging.DecidePendingInvite(r.Context(), actor, messagingapp.DecidePendingInviteInput{
		InviteID:  inviteID,
		Action:    strings.TrimSpace(body.Action),
		Direction: strings.TrimSpace(body.Direction),
	})
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, pendingInviteDecidedToJSON(res))
}

func pendingInviteDecidedToJSON(res messagingapp.DecidePendingInviteResult) pendingInviteDecidedJSON {
	resp := pendingInviteDecidedJSON{
		OK:        true,
		InviteID:  res.Invite.ID,
		ThreadID:  res.Invite.ThreadID,
		State:     res.Invite.State,
		Action:    res.Action,
		Direction: res.Direction,
	}
	if res.Participant != nil {
		participant := httpx.ParticipantToJSON(*res.Participant)
		resp.Participant = &participant
	}
	return resp
}
