package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	messaginghttp "odea/server/internal/adapters/httpapi/messaging"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	incidentsapp "odea/server/internal/app/incidents"
	machinesapp "odea/server/internal/app/machines"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	projectsapp "odea/server/internal/app/projects"
	sessionapp "odea/server/internal/app/session"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	uiports "odea/server/internal/ports/ui"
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
	Messaging        *messagingapp.Service
	Content          *contentapp.Service
	Orchestration    *orchestrationapp.Service
	Projects         *projectsapp.Service
	UI               *uiapp.Service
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

// messagingReadAdapter converts the messaging identity rows to the read model's.
type messagingReadAdapter struct {
	*messagingapp.Service
}

func (a messagingReadAdapter) ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]httpx.AgentIdentityRaw, error) {
	rows, err := a.Service.ListAgentIdentityRows(ctx, agentIDs)
	if err != nil {
		return nil, err
	}
	out := make([]httpx.AgentIdentityRaw, len(rows))
	for i, r := range rows {
		out[i] = httpx.AgentIdentityRaw(r)
	}
	return out, nil
}

func (a messagingReadAdapter) ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]httpx.SessionRuntimeRaw, error) {
	rows, err := a.Service.ListSessionRuntimeRows(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	out := make([]httpx.SessionRuntimeRaw, len(rows))
	for i, r := range rows {
		out[i] = httpx.SessionRuntimeRaw(r)
	}
	return out, nil
}

func (a messagingReadAdapter) ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]httpx.SessionListRaw, error) {
	rows, err := a.Service.ListSessionListRows(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	out := make([]httpx.SessionListRaw, len(rows))
	for i, r := range rows {
		out[i] = httpx.SessionListRaw(r)
	}
	return out, nil
}

type uiReadAdapter struct {
	*uiapp.Service
}

func (a uiReadAdapter) ResolveTextRefs(ctx context.Context, viewerUserID int64, targets httpx.TextRefTargets) ([]httpx.TextRefQueryRow, error) {
	rows, err := a.Service.ResolveTextRefs(ctx, viewerUserID, uiports.UITextRefTargets{
		ThreadIDs:   targets.ThreadIDs,
		MessageIDs:  targets.MessageIDs,
		DocumentIDs: targets.DocumentIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make([]httpx.TextRefQueryRow, len(rows))
	for i, r := range rows {
		out[i] = httpx.TextRefQueryRow{
			Kind:             r.Kind,
			ID:               r.ID,
			ThreadID:         r.ThreadID,
			Title:            r.Title,
			ThreadTitle:      r.ThreadTitle,
			AuthorName:       r.AuthorName,
			AgentType:        r.AgentType,
			OwnerUserID:      r.OwnerUserID,
			OwnerDisplayName: r.OwnerDisplayName,
			CreatedAt:        r.CreatedAt,
		}
	}
	return out, nil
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
		rd.Messaging = messagingReadAdapter{rt.deps.Messaging}
	}
	if ui := rt.deps.UI; ui != nil {
		rd.UI = uiReadAdapter{ui}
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
	return httpx.AuthMiddleware(resolve, logger, isReservedPath)
}

func serviceCredentials(c httpx.AuthCredentials) authports.AuthCredentials {
	return authports.NewAuthCredentials(string(c.MachineToken), c.SessionRef, string(c.InterfaceCookie),
		c.HasInterfaceHdr, string(c.GatewayToken), c.RemoteIP, c.UserAgent)
}

func extractCredentials(r *http.Request) authports.AuthCredentials {
	return serviceCredentials(httpx.ExtractCredentials(r))
}

func readInterfaceCookie(r *http.Request) string {
	return httpx.ReadInterfaceCookie(r)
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

// registerMessagingRoutes mounts the messaging routes on the router.
func (rt *Router) registerMessagingRoutes() {
	rt.messagingHandler = messaginghttp.Register(rt.mux, messaginghttp.Deps{
		Clock:                   rt.deps.Clock,
		Logger:                  rt.deps.Logger,
		Location:                rt.deps.Location,
		DBReady:                 rt.deps.DBReady,
		Ephemeral:               rt.deps.Ephemeral,
		Messaging:               rt.deps.Messaging,
		Conduct:                 rt.deps.Conduct,
		Reads:                   rt.reads(),
		HasOrchestration:        rt.deps.Orchestration != nil,
		ClaimAgentNews:          rt.claimAgentNews,
		RequestedSessionLevels:  rt.requestedSessionLevels,
		ListOwnedHandoffIDs:     rt.listOwnedHandoffIDs,
		GetSessionThreadReceipt: rt.getSessionThreadReceipt,
		ListThreadTeamNames:     rt.listThreadTeamNames,
		LoadVisibleThread:       rt.loadVisibleThreadForContent,
		LoadThreadForAction:     rt.loadThreadForDeckAction,
		LookupActionActor:       rt.lookupDeckActor,
		EnsureHumanAgent:        rt.ensureHumanAgent,
		RequireUIOperator:       rt.requireUIOperator,
	})
}

// Callbacks handed to the messaging handlers. Each answers "nothing" when the
// service behind it is not configured.

func (rt *Router) claimAgentNews(ctx context.Context, actor domain.Actor) ([]domain.AgentNews, error) {
	if rt.deps.Sessions == nil {
		return nil, nil
	}
	return rt.deps.Sessions.ClaimAgentNews(ctx, actor)
}

func (rt *Router) requestedSessionLevels(ctx context.Context, sessionIDs []int64) map[int64]string {
	if rt.deps.Sessions == nil || len(sessionIDs) == 0 {
		return map[int64]string{}
	}
	out, err := rt.deps.Sessions.RequestedSessionLevels(ctx, sessionIDs)
	if err != nil {
		return map[int64]string{}
	}
	return out
}

func (rt *Router) listOwnedHandoffIDs(ctx context.Context, viewerUserID int64, handoffIDs []int64) (map[int64]bool, error) {
	if rt.deps.UI == nil {
		return map[int64]bool{}, nil
	}
	return rt.deps.UI.ListOwnedHandoffIDs(ctx, viewerUserID, handoffIDs)
}

func (rt *Router) getSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, bool) {
	if rt.deps.UI == nil {
		return 0, false
	}
	return rt.deps.UI.GetSessionThreadReceipt(ctx, sessionID, threadID)
}

func (rt *Router) listThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	if rt.deps.UI == nil {
		return map[int64]string{}, nil
	}
	return rt.deps.UI.ListThreadTeamNames(ctx, threadIDs)
}
