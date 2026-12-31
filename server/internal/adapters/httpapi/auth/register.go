package auth

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// Deps groups the dependencies required by the auth HTTP handlers.
type Deps struct {
	Version           string
	Commit            string
	UnknownMigrations []string
	Clock             ports.Clock
	Logger            *slog.Logger
	Metrics           *httpx.Metrics
	Telemetry         *httpx.UiTelemetryCollector
	FunctionalMetrics *httpx.FunctionalMetricsTracker
	Auth              *authapp.Service
	Conduct           ports.ConductRepository
	RateLimiter       *httpx.IPRateLimiter
	Passkeys          *PasskeyCeremonyStore
	BinariesDir       string
	PasskeyRPID       string
	PasskeyOrigin     string
	PublicURL         string
	QueryCommandUsage func(ctx context.Context, viewerUserID int64, now time.Time) domain.CommandUsageReport
	UpdateStatus      func(ctx context.Context) (domain.UpdateStatus, error)
}

type handler struct {
	deps Deps
}

// Register mounts the authentication, passkey, onboarding, caller identity,
// and admin diagnostic/telemetry routes on mux.
func Register(mux *http.ServeMux, deps Deps) {
	h := &handler{deps: deps}
	mux.HandleFunc("GET /api/v3/onboarding", func(w http.ResponseWriter, r *http.Request) {
		HandleOnboardingText(w, r, h.deps.PublicURL)
	})

	// Admin diagnostics
	mux.HandleFunc("GET /api/v3/admin/refusals", h.handleAdminRefusals)
	mux.HandleFunc("GET /api/v3/admin/write-refusals", h.handleAdminWriteRefusals)

	// Setup and human UI login
	mux.HandleFunc("POST /api/v3/ui/setup", h.handleUISetup)
	mux.HandleFunc("POST /api/v3/ui/login", h.handleUILogin)
	mux.HandleFunc("POST /api/v3/ui/account/code", h.handleUIChangeCode)
	mux.HandleFunc("PATCH /api/v3/ui/account", h.handleUIUpdateAccount)
	mux.HandleFunc("GET /api/v3/ui/account/browsers", h.handleUIListBrowsers)
	mux.HandleFunc("DELETE /api/v3/ui/account/browsers/{browser_id}", h.handleUISignOutBrowser)
	mux.HandleFunc("POST /api/v3/ui/account/browsers/sign-out-others", h.handleUISignOutOtherBrowsers)

	// Caller identity
	mux.HandleFunc("GET /api/v3/me", h.handleGetMe)

	// Cloisonned /admin console overview (strictly sealed to the platform admin).
	mux.HandleFunc("GET /api/v3/admin/overview", h.handleAdminConsoleOverview)

	mux.HandleFunc("PUT /api/v3/admin/users/{user_id}/state", h.handleAdminSetAccountState)
	mux.HandleFunc("GET /api/v3/admin/journal", h.handleAdminJournal)

	mux.HandleFunc("GET /api/v3/admin/access-links", h.handleAdminListAccessLinks)
	mux.HandleFunc("POST /api/v3/admin/users/{user_id}/access-link", h.handleAdminCreateAccessLink)
	mux.HandleFunc("POST /api/v3/admin/access-links/{link_id}/revoke", h.handleAdminRevokeAccessLink)
	mux.HandleFunc("POST /api/v3/ui/access-link", h.handleUIRedeemAccessLink)
	mux.HandleFunc("POST /api/v3/admin/administration-accounts", h.handleAdminCreateAdministrationAccount)
	mux.HandleFunc("POST /api/v3/admin/users/{user_id}/administrator/withdraw", h.handleAdminWithdrawAdministrator)

	h.registerPasskeyRoutes(mux)
	h.registerOnboardingRoutes(mux)
	h.registerAdminTelemetryRoutes(mux)
}
