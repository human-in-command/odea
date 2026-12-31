package machines

import (
	"context"
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// AccountMarks is what an owner declares for one of their tool accounts.
type AccountMarks struct {
	ZDR        domain.ZDRMark
	Supervised bool
}

// Deps groups the dependencies required by the machines and enrollment HTTP handlers.
type Deps struct {
	Clock              ports.Clock
	Logger             *slog.Logger
	Ephemeral          ports.PresenceStore
	EventBus           ports.EventBus
	DBReady            bool
	Machines           *machinesapp.Service
	Enrollment         *machinesapp.EnrollmentService
	Reads              *httpx.ReadModel
	RateLimiter        *httpx.IPRateLimiter
	PublishedPublicKey func() string
	LoadAccountMarks   func(ctx context.Context, ownerUserID int64) (map[int64]AccountMarks, error)
	LoadProjectIndex   func(ctx context.Context, userID int64) (*domain.ProjectIndex, error)
	LoadSessionSpaces  func(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart)
	HasOrchestration   bool
	MachineLoad        machinesports.MachineLoadRepository
	// LoadLaunchConsentRequests follows the owner's consents, by installation.
	LoadLaunchConsentRequests func(ctx context.Context, ownerUserID int64) (map[int64]*apiv3.LaunchConsentRequest, error)
}

// Handler serves machines and enrollment HTTP endpoints.
type Handler struct {
	deps Deps
}

// Register mounts the machine enrollment, installation enrollment, connector
// self-revocation, and machine inventory routes on mux and returns the Handler.
func Register(mux *http.ServeMux, deps Deps) *Handler {
	h := &Handler{deps: deps}

	// Machine enrollment device flow
	mux.HandleFunc("POST /api/v3/enroll", h.handleEnroll)
	mux.HandleFunc("GET /api/v3/enroll/{code}", h.handleGetEnrollment)
	mux.HandleFunc("POST /api/v3/enroll/token", h.handleEnrollToken)
	mux.HandleFunc("POST /api/v3/admin/enrollments/{user_code}/approve", h.handleApproveEnrollment)
	mux.HandleFunc("POST /api/v3/admin/enrollments/{user_code}/deny", h.handleDenyEnrollment)
	mux.HandleFunc("POST /api/v3/ui/enroll/{user_code}/approve", h.handleApproveEnrollment)

	// Enrollment installation code verification, exchange, and connector self-revocation
	mux.HandleFunc("POST /api/v3/enroll/installation", h.handleEnrollInstallation)
	mux.HandleFunc("POST /api/v3/enroll/installation/verify", h.handleVerifyEnrollInstallation)
	mux.HandleFunc("POST /api/v3/connector/revoke", h.handleConnectorRevoke)

	// Machines views and repository proposals
	mux.HandleFunc("GET /api/v3/machines", h.handleMachinesParity)
	if h.deps.MachineLoad != nil {
		mux.HandleFunc("PUT /api/v3/connector/machine-load", h.handlePutMachineLoad)
	}
	mux.HandleFunc("GET /api/v3/ui/machines", h.handleListUIMachines)
	mux.HandleFunc("GET /api/v3/admin/machines", h.handleListAdminMachines)
	mux.HandleFunc("POST /api/v3/projects/propose", h.handleProposeRepository)

	mux.HandleFunc("POST /api/v3/connector/project-commands", h.handleReportProjectCommands)
	mux.HandleFunc("GET /api/v3/ui/machines/{id}/project-commands", h.handleListProjectCommands)
	mux.HandleFunc("POST /api/v3/ui/machines/project-commands/approve", h.handleApproveProjectCommands)
	mux.HandleFunc("POST /api/v3/ui/machines/project-commands/withdraw", h.handleWithdrawProjectCommands)

	return h
}
