package ui

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Fields follow the sorted JSON names, the order the former map encoder used.
type SessionUser struct {
	DisplayName   string             `json:"display_name"`
	Email         string             `json:"email"`
	Kind          domain.AccountKind `json:"kind"`
	Login         string             `json:"login"`
	PlatformAdmin bool               `json:"platform_admin"`
	ShortCode     bool               `json:"short_code"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type SessionResponse struct {
	Authenticated bool         `json:"authenticated"`
	CodeDefined   bool         `json:"code_defined"`
	Lang          string       `json:"lang"`
	LockedForS    int          `json:"locked_for_s"`
	LoginRequired bool         `json:"login_required"`
	Passkeys      bool         `json:"passkeys"`
	SetupRequired bool         `json:"setup_required"`
	Timezone      string       `json:"timezone,omitempty"`
	User          *SessionUser `json:"user"`
}

type DisplayResponse = apiv3.DisplayPreferenceResponse

// Fields follow the sorted JSON names, the order the former map encoder used.
type VersionResponse struct {
	Modules     []string `json:"modules"`
	Stylesheets []string `json:"stylesheets"`
	Version     string   `json:"version"`
}

func (h *Handler) handleUISession(w http.ResponseWriter, r *http.Request) {
	if h.deps.AuthSessionState == nil {
		httpx.WriteJSON(w, http.StatusOK, SessionResponse{
			Authenticated: false,
			SetupRequired: true,
			Lang:          detectRequestLang(r),
			CodeDefined:   false,
			LoginRequired: false,
			LockedForS:    0,
			Passkeys:      false,
			Timezone:      domain.LocationOrUTC(h.deps.Location).String(),
			User:          nil,
		})
		return
	}
	cookieVal := httpx.ReadInterfaceCookie(r)
	st, err := h.deps.AuthSessionState(r.Context(), cookieVal)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var lockedForS int
	if h.deps.CheckLoginLock != nil {
		lockedForS = h.deps.CheckLoginLock(r.Context(), httpx.ClientIP(r), "")
	}
	var userPayload *SessionUser
	if st.User != nil {
		userPayload = &SessionUser{
			Login:         st.User.Login,
			DisplayName:   st.User.DisplayName,
			Email:         st.User.Email,
			Kind:          st.User.Kind,
			PlatformAdmin: st.User.PlatformAdmin,
			ShortCode:     st.ShortCode,
		}
	}
	var hasPasskeys bool
	if h.deps.PasskeysAvailable != nil {
		hasPasskeys = h.deps.PasskeysAvailable(r)
	}
	if hasPasskeys && h.deps.UI != nil {
		if ok, err := h.deps.UI.HasPasskeyFactors(r.Context()); err == nil { // best effort: the passkey button stays offered
			hasPasskeys = ok
		}
	}
	httpx.WriteJSON(w, http.StatusOK, SessionResponse{
		Authenticated: st.Authenticated,
		SetupRequired: st.SetupRequired,
		Lang:          detectRequestLang(r),
		CodeDefined:   st.CodeDefined,
		LoginRequired: st.LoginRequired,
		LockedForS:    lockedForS,
		Passkeys:      hasPasskeys,
		Timezone:      domain.LocationOrUTC(h.deps.Location).String(),
		User:          userPayload,
	})
}

func (h *Handler) handleGetDisplay(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Sign in or provide a valid session token.",
		))
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	val, err := h.deps.UI.GetDisplayPreference(r.Context(), actor, strings.HasPrefix(r.URL.Path, "/api/v3/ui/"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DisplayResponse{
		Display: val,
	})
}

func (h *Handler) handleSetDisplay(w http.ResponseWriter, r *http.Request) {
	uiScoped := strings.HasPrefix(r.URL.Path, "/api/v3/ui/")
	var actor domain.Actor
	if uiScoped {
		var err error
		actor, err = h.requireUIOperator(r)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	} else {
		actor, _ = httpx.ActorFromContext(r.Context())
		if !actor.IsAuthenticated() {
			httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(
				apiv3.CodeMissingToken,
				"Authentication is required.",
				"Sign in or provide a valid session token.",
			))
			return
		}
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	var body displayBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	val, err := h.deps.UI.SetDisplayPreference(r.Context(), actor, uiScoped, body.Display)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DisplayResponse{
		Display: val,
	})
}

func (h *Handler) handleUIVersion(w http.ResponseWriter, _ *http.Request) {
	var ver string
	if h.deps.StaticAssetVersion != nil {
		ver = h.deps.StaticAssetVersion()
	}
	if ver == "" {
		ver = h.deps.Version
	}
	if ver == "" {
		ver = "dev"
	}
	var stylesheets, modules []string
	if h.deps.ListStaticStylesheets != nil {
		stylesheets = h.deps.ListStaticStylesheets()
	}
	if h.deps.ListStaticModules != nil {
		modules = h.deps.ListStaticModules()
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, VersionResponse{
		Version:     ver,
		Stylesheets: stylesheets,
		Modules:     modules,
	})
}
