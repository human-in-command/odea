package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	incidentsapp "odea/server/internal/app/incidents"
	machinesapp "odea/server/internal/app/machines"
	projectsapp "odea/server/internal/app/projects"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
)

// Dependencies groups all services and infrastructure hooks needed by the HTTP router.
type Dependencies struct {
	Version     string
	Commit      string
	Clock       ports.Clock
	Location    *time.Location // instance time zone (nil: UTC)
	Logger      *slog.Logger
	Metrics     *httpx.Metrics
	ReadyCheck  func(ctx context.Context) error
	ShutdownCtx context.Context

	DBReady          bool // a database backs the instance
	Auth             *authapp.Service
	Enrollment       *machinesapp.EnrollmentService
	Machines         *machinesapp.Service
	Sessions         *sessionapp.Service
	Messaging        *app.MessagingService
	Content          *contentapp.Service
	Orchestration    *app.OrchestrationService
	Projects         *projectsapp.Service
	UI               *app.UIService
	Incidents        *incidentsapp.Service
	Conduct          ports.ConductRepository
	CommandUsage     ports.CommandUsageRepository
	PublicAgentNames ports.PublicAgentNameResolver
	TeamContexts     ports.TeamContextRepository
	EventBus         ports.EventBus
	Ephemeral        ports.EphemeralStore

	SSEHeartbeatInterval time.Duration
	StaticDir            string
	BinariesDir          string
	PasskeyRPID          string
	PasskeyOrigin        string
	PublicURL            string // public address handed to guests; same option as PasskeyOrigin
}

const healthWriteProbeTTL = 60 * time.Second

func (rt *Router) probeDBWrite(ctx context.Context, now time.Time, force bool) (ok bool, checkedAt time.Time, errMsg string) {
	if !rt.deps.DBReady || rt.deps.Auth == nil {
		if rt.deps.ReadyCheck != nil {
			if err := rt.deps.ReadyCheck(ctx); err != nil {
				return false, now, err.Error()
			}
		}
		return true, now, ""
	}

	rt.healthWriteMu.Lock()
	defer rt.healthWriteMu.Unlock()

	if !force && rt.healthWriteOK && !rt.healthWriteAt.IsZero() &&
		!now.Before(rt.healthWriteAt) && now.Sub(rt.healthWriteAt) < healthWriteProbeTTL {
		return true, rt.healthWriteAt, ""
	}

	if err := rt.deps.Auth.ProbeWrite(ctx, now); err != nil {
		rt.healthWriteOK = false
		rt.healthWriteAt = now
		rt.healthWriteErr = err.Error()
		return false, now, err.Error()
	}

	rt.healthWriteOK = true
	rt.healthWriteAt = now
	rt.healthWriteErr = ""
	return true, now, ""
}

type sessionReadAdapter struct {
	svc *sessionapp.Service
}

func (a sessionReadAdapter) ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) []httpx.DeclaredModelsRow {
	rows := a.svc.ListInstallationsDeclaredModels(ctx, machineIDs)
	out := make([]httpx.DeclaredModelsRow, len(rows))
	for i, r := range rows {
		out[i] = httpx.DeclaredModelsRow{
			MachineID: r.MachineID,
			Tool:      r.Tool,
			ModelsRaw: r.ModelsRaw,
		}
	}
	return out
}

func (a sessionReadAdapter) ListActiveToolOutages(ctx context.Context, machineIDs []int64, now time.Time) ([]domain.ToolOutage, error) {
	return a.svc.ListActiveToolOutages(ctx, machineIDs, now)
}

// reads wires the shared read model to the services of the instance.
func (rt *Router) reads() *httpx.ReadModel {
	rd := &httpx.ReadModel{
		Clock:            rt.deps.Clock,
		Ephemeral:        rt.deps.Ephemeral,
		PublicAgentNames: rt.deps.PublicAgentNames,
		Teams:            rt.deps.TeamContexts,
		PresenceTracker:  rt.presence,
		NameCacheFrom:    httpx.RequestPublicNames,
		DBReady:          rt.deps.DBReady,
	}
	if rt.deps.Messaging != nil {
		rd.Messaging = rt.deps.Messaging
	}
	if ui := rt.deps.UI; ui != nil {
		rd.UI = ui
		rd.LoadContexts = func(ctx context.Context, userID int64, threadIDs []int64) map[int64]httpx.ThreadContext {
			return threadContextsFromApp(ui.LoadThreadContexts(ctx, userID, threadIDs))
		}
		rd.LoadContextsWith = func(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex) map[int64]httpx.ThreadContext {
			return threadContextsFromApp(ui.LoadThreadContextsWith(ctx, userID, threadIDs, idx))
		}
	}
	if rt.deps.Sessions != nil {
		rd.Sessions = sessionReadAdapter{svc: rt.deps.Sessions}
	}
	if rt.deps.Orchestration != nil {
		rd.Orchestration = rt.deps.Orchestration
	}
	return rd
}

// authenticate is the authentication middleware over the auth service.
func authenticate(authSvc *authapp.Service, logger *slog.Logger) func(http.Handler) http.Handler {
	var resolve func(context.Context, httpx.AuthCredentials) (domain.Actor, error)
	if authSvc != nil {
		resolve = func(ctx context.Context, c httpx.AuthCredentials) (domain.Actor, error) {
			return authSvc.ResolveActor(ctx, serviceCredentials(c))
		}
	}
	return httpx.AuthMiddleware(resolve, logger, isPublicOrigin, isReservedPath)
}

func serviceCredentials(c httpx.AuthCredentials) authports.AuthCredentials {
	return authports.NewAuthCredentials(string(c.MachineToken), c.SessionRef, string(c.InterfaceCookie),
		c.HasInterfaceHdr, string(c.GatewayToken), c.RemoteIP, c.UserAgent)
}

func isPublicOrigin(ip string) bool { return authapp.ClassifyOrigin(ip) == "public" }

func extractCredentials(r *http.Request) authports.AuthCredentials {
	return serviceCredentials(httpx.ExtractCredentials(r, isPublicOrigin))
}

func readInterfaceCookie(r *http.Request) string {
	return httpx.ReadInterfaceCookie(r, isPublicOrigin)
}

func (rt *Router) lookupHumanDisplayName(ctx context.Context, userID int64) string {
	if rt.deps.Sessions == nil || userID <= 0 {
		return ""
	}
	name, err := rt.deps.Sessions.GetUserDisplayName(ctx, userID)
	if err != nil {
		return ""
	}
	return name
}
