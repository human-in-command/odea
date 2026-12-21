package httpapi

import (
	"net/http"
	"strings"

	authhttp "odea/server/internal/adapters/httpapi/auth"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiSessionUser struct {
	DisplayName   string `json:"display_name"`
	Email         string `json:"email"`
	Login         string `json:"login"`
	PlatformAdmin bool   `json:"platform_admin"`
	ShortCode     bool   `json:"short_code"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiSessionResponse struct {
	Authenticated bool           `json:"authenticated"`
	CodeDefined   bool           `json:"code_defined"`
	Lang          string         `json:"lang"`
	LockedForS    int            `json:"locked_for_s"`
	LoginRequired bool           `json:"login_required"`
	Passkeys      bool           `json:"passkeys"`
	SetupRequired bool           `json:"setup_required"`
	User          *uiSessionUser `json:"user"`
}

type uiDisplayResponse struct {
	Display domain.MessageDisplay `json:"display"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiVersionResponse struct {
	Modules     []string `json:"modules"`
	Stylesheets []string `json:"stylesheets"`
	Version     string   `json:"version"`
}

func (rt *Router) handleUISession(w http.ResponseWriter, r *http.Request) {
	if rt.deps.Auth == nil {
		httpx.WriteJSON(w, http.StatusOK, uiSessionResponse{
			Authenticated: false,
			SetupRequired: true,
			Lang:          detectRequestLang(r),
			CodeDefined:   false,
			LoginRequired: false,
			LockedForS:    0,
			Passkeys:      false,
			User:          nil,
		})
		return
	}
	cookieVal := extractInterfaceCookie(r)
	st, err := rt.deps.Auth.SessionState(r.Context(), cookieVal)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	lockedForS := rt.deps.Auth.CheckLoginLock(r.Context(), httpx.ClientIP(r), "")
	var userPayload *uiSessionUser
	if st.User != nil {
		userPayload = &uiSessionUser{
			Login:         st.User.Login,
			DisplayName:   st.User.DisplayName,
			Email:         st.User.Email,
			PlatformAdmin: st.User.PlatformAdmin,
			ShortCode:     st.ShortCode,
		}
	}
	hasPasskeys := authhttp.PasskeysAvailable(r, rt.deps.PasskeyRPID)
	if hasPasskeys && rt.deps.UI != nil {
		if ok, err := rt.deps.UI.HasPasskeyFactors(r.Context()); err == nil {
			hasPasskeys = ok
		}
	}
	httpx.WriteJSON(w, http.StatusOK, uiSessionResponse{
		Authenticated: st.Authenticated,
		SetupRequired: st.SetupRequired,
		Lang:          detectRequestLang(r),
		CodeDefined:   st.CodeDefined,
		LoginRequired: st.LoginRequired,
		LockedForS:    lockedForS,
		Passkeys:      hasPasskeys,
		User:          userPayload,
	})
}

func (rt *Router) handleGetDisplay(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Sign in or provide a valid session token.",
		))
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	val, err := rt.deps.UI.GetDisplayPreference(r.Context(), actor, strings.HasPrefix(r.URL.Path, "/api/v3/ui/"))
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, uiDisplayResponse{
		Display: val,
	})
}

func (rt *Router) handleSetDisplay(w http.ResponseWriter, r *http.Request) {
	uiScoped := strings.HasPrefix(r.URL.Path, "/api/v3/ui/")
	var actor domain.Actor
	if uiScoped {
		var err error
		actor, err = rt.requireUIOperator(r)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	} else {
		actor, _ = httpx.ActorFromContext(r.Context())
		if !actor.IsAuthenticated() {
			httpx.WriteError(w, r, rt.deps.Logger, domain.Unauthorized(
				apiv3.CodeMissingToken,
				"Authentication is required.",
				"Sign in or provide a valid session token.",
			))
			return
		}
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	var body struct {
		Display string `json:"display"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	val, err := rt.deps.UI.SetDisplayPreference(r.Context(), actor, uiScoped, body.Display)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, uiDisplayResponse{
		Display: val,
	})
}

func (rt *Router) handleUIVersion(w http.ResponseWriter, _ *http.Request) {
	ver := rt.staticAssetVersion()
	if ver == "" {
		ver = rt.deps.Version
	}
	if ver == "" {
		ver = "dev"
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, uiVersionResponse{
		Version:     ver,
		Stylesheets: rt.listStaticStylesheets(),
		Modules:     rt.listStaticModules(),
	})
}
