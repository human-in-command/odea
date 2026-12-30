package auth

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type uiBrowserJSON struct {
	ID         int64     `json:"id"`
	Browser    string    `json:"browser"`
	IP         string    `json:"ip"`
	SignedInAt time.Time `json:"signed_in_at"`
	LastUsedOn *string   `json:"last_used_on"`
	Current    bool      `json:"current"`
}

type uiBrowsersResponseJSON struct {
	Items []uiBrowserJSON `json:"items"`
}

type uiBrowserSignOutResponseJSON struct {
	SignedOut int64 `json:"signed_out"`
}

func (h *handler) handleUIListBrowsers(writer http.ResponseWriter, request *http.Request) {
	actor, ok := h.browsersActor(writer, request)
	if !ok {
		return
	}
	items, err := h.deps.Auth.ListBrowserSessions(request.Context(), actor.UserID, httpx.ReadInterfaceCookie(request))
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	out := uiBrowsersResponseJSON{Items: make([]uiBrowserJSON, 0, len(items))}
	for _, item := range items {
		out.Items = append(out.Items, browserJSON(item))
	}
	httpx.WriteJSON(writer, http.StatusOK, out)
}

func (h *handler) handleUISignOutBrowser(writer http.ResponseWriter, request *http.Request) {
	actor, ok := h.browsersActor(writer, request)
	if !ok {
		return
	}
	browserID, err := httpx.ParsePositiveID(request.PathValue("browser_id"), "browser_id")
	if err == nil {
		err = h.deps.Auth.SignOutBrowser(request.Context(), actor.UserID, browserID, httpx.ReadInterfaceCookie(request))
	}
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, uiBrowserSignOutResponseJSON{SignedOut: 1})
}

func (h *handler) handleUISignOutOtherBrowsers(writer http.ResponseWriter, request *http.Request) {
	actor, ok := h.browsersActor(writer, request)
	if !ok {
		return
	}
	count, err := h.deps.Auth.SignOutOtherBrowsers(request.Context(), actor.UserID, httpx.ReadInterfaceCookie(request))
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, uiBrowserSignOutResponseJSON{SignedOut: count})
}

func (h *handler) browsersActor(writer http.ResponseWriter, request *http.Request) (domain.Actor, bool) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return domain.Actor{}, false
	}
	return actor, h.ensureAuthService(writer, request)
}

func browserJSON(item domain.BrowserSession) uiBrowserJSON {
	out := uiBrowserJSON{
		ID:         item.ID,
		Browser:    item.Browser,
		IP:         item.IP,
		SignedInAt: item.CreatedAt,
		Current:    item.Current,
	}
	if item.LastUsedOn != nil {
		day := item.LastUsedOn.Format(time.DateOnly)
		out.LastUsedOn = &day
	}
	return out
}
