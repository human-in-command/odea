package auth

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type accessLinkJSON struct {
	ID        int64                  `json:"id"`
	UserID    int64                  `json:"user_id"`
	State     domain.AccessLinkState `json:"state"`
	CreatedAt string                 `json:"created_at"`
	ExpiresAt string                 `json:"expires_at"`
}

type accessLinksJSON struct {
	Items []accessLinkJSON `json:"items"`
}

type createdAccessLinkJSON struct {
	Link  accessLinkJSON `json:"link"`
	Login string         `json:"login"`
	URL   string         `json:"url"`
}

type accessLinkAccountJSON struct {
	Login string `json:"login"`
}

func (h *handler) accessLinkView(link domain.AccessLink) accessLinkJSON {
	return accessLinkJSON{
		ID:        link.ID,
		UserID:    link.UserID,
		State:     link.State(h.deps.Clock.Now().UTC()),
		CreatedAt: link.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: link.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

func (h *handler) handleAdminListAccessLinks(writer http.ResponseWriter, request *http.Request) {
	if _, err := h.requireAdminConsoleOperator(request); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	links, err := h.deps.Auth.ListAccessLinks(request.Context())
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	items := make([]accessLinkJSON, 0, len(links))
	for _, link := range links {
		items = append(items, h.accessLinkView(link))
	}
	httpx.WriteJSON(writer, http.StatusOK, accessLinksJSON{Items: items})
}

func (h *handler) handleAdminCreateAccessLink(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireAdminConsoleOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	userID, err := httpx.ParsePositiveID(request.PathValue("user_id"), "user_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body accessLinkCreateBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	base, err := httpx.ResolveOnboardingBaseURL(h.deps.PublicURL, request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	created, err := h.deps.Auth.CreateAccessLink(request.Context(), authapp.AccessLinkRequest{
		ActorUserID:  actor.UserID,
		ActorLogin:   actor.UserLogin,
		CurrentCode:  body.CurrentCode,
		TargetUserID: userID,
		RemoteIP:     httpx.ClientIP(request),
		UserAgent:    request.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.writeCreatedAccessLink(writer, base, created)
}

func (h *handler) handleAdminCreateAdministrationAccount(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireAdminConsoleOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body administrationAccountBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	base, err := httpx.ResolveOnboardingBaseURL(h.deps.PublicURL, request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	created, err := h.deps.Auth.CreateAdministrationAccount(request.Context(), authapp.AdministrationAccountRequest{
		ActorUserID: actor.UserID,
		ActorLogin:  actor.UserLogin,
		CurrentCode: body.CurrentCode,
		Login:       body.Login,
		DisplayName: body.DisplayName,
		RemoteIP:    httpx.ClientIP(request),
		UserAgent:   request.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.writeCreatedAccessLink(writer, base, created)
}

func (h *handler) writeCreatedAccessLink(writer http.ResponseWriter, base string, created authapp.CreatedAccessLink) {
	httpx.WriteJSON(writer, http.StatusCreated, createdAccessLinkJSON{
		Link:  h.accessLinkView(created.Link),
		Login: created.Login,
		URL:   strings.TrimRight(base, "/") + "/#access=" + created.Token,
	})
}

func (h *handler) handleAdminRevokeAccessLink(writer http.ResponseWriter, request *http.Request) {
	actor, err := h.requireAdminConsoleOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	linkID, err := httpx.ParsePositiveID(request.PathValue("link_id"), "link_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	link, err := h.deps.Auth.RevokeAccessLink(request.Context(), actor.UserID, linkID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, h.accessLinkView(link))
}

func (h *handler) handleUIRedeemAccessLink(writer http.ResponseWriter, request *http.Request) {
	if strings.TrimSpace(request.Header.Get("X-Odea-Interface")) != "1" {
		httpx.WriteError(writer, request, h.deps.Logger, domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"The X-Odea-Interface: 1 header is required to use an access link.",
			"Send X-Odea-Interface: 1 when calling POST /api/v3/ui/access-link.",
		))
		return
	}
	var body accessLinkBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	login, err := h.deps.Auth.RedeemAccessLink(request.Context(), authapp.AccessLinkRedemption{
		Token:     body.Token,
		NewCode:   body.NewCode,
		RemoteIP:  httpx.ClientIP(request),
		UserAgent: request.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, accessLinkAccountJSON{Login: login})
}
