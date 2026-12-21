package auth

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	// SetupIPRateLimitMax is the per-IP setup request budget per window.
	SetupIPRateLimitMax = 20
	// SetupIPRateLimitWindow is the sliding window for setup IP rate limiting.
	SetupIPRateLimitWindow = time.Minute
)

// HandleOnboardingText serves the plain-text getting-started sheet on GET/HEAD /api/v3/onboarding.
func HandleOnboardingText(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "localhost"
	}
	base := scheme + "://" + host
	text := fmt.Sprintf(`Odea — getting started on a machine (%s)

Odea is the messaging system for users' agents. On each machine, a single
executable, odea, lives in ~/.odea/: the host service (declares sessions,
delivers messages, measures usage, launches sessions), tool integration,
agent commands (odea help), installation, updates, and uninstallation.

Install a machine:
  1. In the Odea UI, Machines view: "Connect a machine".
     You get a single-use code (10 min) and a command line to paste.
  2. On the machine, paste the command for your system:
       Linux, macOS : curl -fsS %s/api/v3/installer | sh -s -- <code>
       Windows      : & ([scriptblock]::Create((irm %s/api/v3/installer?os=windows))) <code>
     The bootstrap script downloads the host binary into ~/.odea/bin/,
     verifies its sha256, then runs odea install.
  3. odea install detects tools, folders, repositories, accounts, and
     environments, then enrolls the machine and starts the host service.

Without an installation code: run the same command without <code>; odea install
enrolls via a short code to share with the owner, who approves it in Enrollments.

Without a token:
  GET %s/api/v3/installer[?os=windows]       the bootstrap script
  GET %s/api/v3/onboarding/agora/versions    the current version manifest
`, base, base, base, base, base)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(text))
	}
}

type uiUserJSON struct {
	ID            int64  `json:"id"`
	Login         string `json:"login"`
	DisplayName   string `json:"display_name"`
	Email         string `json:"email"`
	PlatformAdmin bool   `json:"platform_admin"`
}

type uiOrganizationJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type uiSetupResponseJSON struct {
	User         uiUserJSON         `json:"user"`
	Organization uiOrganizationJSON `json:"organization"`
}

func (h *handler) handleUISetup(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get("X-Odea-Interface")) != "1" {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"The X-Odea-Interface: 1 header is required for setup.",
			"Send X-Odea-Interface: 1 when calling POST /api/v3/ui/setup.",
		))
		return
	}
	if h.deps.RateLimiter != nil {
		if err := h.deps.RateLimiter.Check(
			r.Context(),
			"ui:setup",
			r,
			SetupIPRateLimitMax,
			SetupIPRateLimitWindow,
			"Too many setup requests from this IP address.",
			"Wait a minute before trying again.",
		); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	var body struct {
		Login            string `json:"login"`
		Email            string `json:"email"`
		DisplayName      string `json:"display_name"`
		OrganizationName string `json:"organization_name"`
		PersonalCode     string `json:"personal_code"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Auth.Setup(r.Context(), authapp.SetupInput{
		Login:            body.Login,
		Email:            body.Email,
		DisplayName:      body.DisplayName,
		OrganizationName: body.OrganizationName,
		PersonalCode:     body.PersonalCode,
		RemoteIP:         httpx.ClientIP(r),
		UserAgent:        r.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	httpx.SetInterfaceCookie(w, r, res.CookieToken, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusCreated, uiSetupResponseJSON{
		User: uiUserJSON{
			ID:            res.User.ID,
			Login:         res.User.Login,
			DisplayName:   res.User.DisplayName,
			Email:         res.User.Email,
			PlatformAdmin: res.User.PlatformAdmin,
		},
		Organization: uiOrganizationJSON{
			ID:   res.Organization.ID,
			Name: res.Organization.Name,
		},
	})
}

type uiLoginResponseJSON struct {
	User uiUserJSON `json:"user"`
}

func (h *handler) handleUILogin(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get("X-Odea-Interface")) != "1" {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeInterfaceHeaderMiss,
			"The X-Odea-Interface: 1 header is required for login.",
			"Send X-Odea-Interface: 1 when calling POST /api/v3/ui/login.",
		))
		return
	}
	var body struct {
		Login string `json:"login"`
		Code  string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Auth.Login(r.Context(), authapp.LoginInput{
		Login:     body.Login,
		Code:      body.Code,
		RemoteIP:  httpx.ClientIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.SetInterfaceCookie(w, r, res.CookieToken, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, uiLoginResponseJSON{
		User: uiUserJSON{
			ID:            res.User.ID,
			Login:         res.User.Login,
			DisplayName:   res.User.DisplayName,
			Email:         res.User.Email,
			PlatformAdmin: res.User.PlatformAdmin,
		},
	})
}
