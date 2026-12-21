package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	authapp "odea/server/internal/app/auth"
	incidentsapp "odea/server/internal/app/incidents"
	machinesapp "odea/server/internal/app/machines"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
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
	Sessions         *app.SessionService
	Messaging        *app.MessagingService
	Content          *app.ContentService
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

func (rt *Router) handleListConnectorSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	list, err := rt.deps.Sessions.ListConnectorSessions(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := sessionsToJSON(list)
	if len(list) > 0 {
		sids := make([]int64, 0, len(list))
		for _, s := range list {
			sids = append(sids, s.ID)
		}
		type connMeta struct {
			deliverer  *string
			measuredAt *time.Time
		}
		metaByID := make(map[int64]connMeta, len(sids))
		for _, m := range rt.deps.Sessions.ListConnectorSessionMeta(r.Context(), sids) {
			metaByID[m.SessionID] = connMeta{deliverer: m.Deliverer, measuredAt: m.MeasuredAt}
		}
		for i, s := range list {
			if cm, ok := metaByID[s.ID]; ok {
				items[i].Deliverer = httpx.OptPtr(cm.deliverer)
				items[i].MeasuredAt = httpx.OptPtr(httpx.NullableTimeStr(cm.measuredAt))
			} else {
				items[i].Deliverer = httpx.OptNull[string]()
				items[i].MeasuredAt = httpx.OptNull[string]()
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorSessionsResponse{
		Machine:  actor.MachineName,
		Sessions: items,
	})
}

// reads wires the shared read model to the services of the instance.
func (rt *Router) reads() *httpx.ReadModel {
	rd := &httpx.ReadModel{
		Clock:            rt.deps.Clock,
		Ephemeral:        rt.deps.Ephemeral,
		PublicAgentNames: rt.deps.PublicAgentNames,
		Teams:            rt.deps.TeamContexts,
		PresenceTracker:  rt.presence,
		NameCacheFrom:    requestPublicNames,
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
		rd.Sessions = rt.deps.Sessions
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
