package auth

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type uiCodeChangeResponseJSON struct {
	Changed bool `json:"changed"`
}

func (h *handler) handleUIChangeCode(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// The browser session that asks is the one that stays open.
	cookie := httpx.ReadInterfaceCookie(r)
	if cookie == "" {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only a signed-in browser can change the personal code.",
			"Sign in to the web interface and change it there.",
		))
		return
	}
	var body accountCodeBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		// The decoder's error can quote what was sent: it is not kept, so that no
		// code reaches the logs.
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Request body is not valid JSON.",
			"Send current_code and new_code as two strings.",
		))
		return
	}
	if !h.ensureAuthService(w, r) {
		return
	}
	if err := h.deps.Auth.ChangePersonalCode(r.Context(), authapp.ChangeCodeInput{
		UserID:      actor.UserID,
		UserLogin:   actor.UserLogin,
		CookieToken: cookie,
		CurrentCode: body.CurrentCode,
		NewCode:     body.NewCode,
		RemoteIP:    httpx.ClientIP(r),
		UserAgent:   r.UserAgent(),
	}); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, uiCodeChangeResponseJSON{Changed: true})
}

type uiAccountProfileResponseJSON struct {
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

func (h *handler) handleUIUpdateAccount(writer http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body accountProfileBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Request body is not valid JSON.",
			"Send display_name, email and current_code as strings.",
		))
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	user, err := h.deps.Auth.ChangeAccountProfile(request.Context(), authapp.ProfileChangeInput{
		UserID:      actor.UserID,
		UserLogin:   actor.UserLogin,
		CookieToken: httpx.ReadInterfaceCookie(request),
		DisplayName: body.DisplayName,
		Email:       body.Email,
		CurrentCode: stringOrEmpty(body.CurrentCode),
		RemoteIP:    httpx.ClientIP(request),
		UserAgent:   request.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, uiAccountProfileResponseJSON{
		Login:       user.Login,
		DisplayName: user.DisplayName,
		Email:       user.Email,
	})
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
