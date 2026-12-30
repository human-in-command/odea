package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	authhttp "odea/server/internal/adapters/httpapi/auth"
	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	incidentshttp "odea/server/internal/adapters/httpapi/incidents"
	machineshttp "odea/server/internal/adapters/httpapi/machines"
	memoryhttp "odea/server/internal/adapters/httpapi/memory"
	messaginghttp "odea/server/internal/adapters/httpapi/messaging"
	orchestrationhttp "odea/server/internal/adapters/httpapi/orchestration"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	sessionhttp "odea/server/internal/adapters/httpapi/session"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// Router holds the HTTP handlers and exposes the fully wrapped http.Handler.
type Router struct {
	deps                 Dependencies
	mux                  *http.ServeMux
	passkeys             *authhttp.PasskeyCeremonyStore
	telemetry            *httpx.UiTelemetryCollector
	functionalMetrics    *httpx.FunctionalMetricsTracker
	thumbCache           *httpx.ThumbnailCache
	presence             *httpx.UserPresenceTracker
	ipLimiter            *httpx.IPRateLimiter
	machinesHandler      *machineshttp.Handler
	contentHandler       *contenthttp.Handler
	messagingHandler     *messaginghttp.Handler
	orchestrationHandler *orchestrationhttp.Handler
	uiHandler            *uihttp.Handler
	healthWriteMu        sync.Mutex
	healthWriteAt        time.Time
	healthWriteOK        bool
	healthWriteErr       string
}

// NewRouter constructs the /api/v3/ HTTP handler with its middleware chain.
func NewRouter(deps Dependencies) http.Handler {
	r, deps := newRouter(deps)
	var h http.Handler = http.HandlerFunc(r.serveMuxWithJSONErrors)
	h = httpx.PresenceMiddleware(r.presence, r.deps.Clock, h)
	authed := authenticate(deps.Auth, deps.Logger)(h)
	h = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if (req.Method == http.MethodGet || req.Method == http.MethodHead) && req.URL.Path == "/api/v3/onboarding" {
			authhttp.HandleOnboardingText(w, req, r.deps.PublicURL)
			return
		}
		authed.ServeHTTP(w, req)
	})
	h = httpx.CompressMiddleware(h)
	h = httpx.ObservabilityMiddleware(deps.Logger, deps.Metrics, r.telemetry, r.functionalMetrics)(httpx.NULURLMiddleware(deps.Logger, h))
	h = httpx.RequestIDMiddleware(h)
	h = httpx.ShutdownContextMiddleware(deps.ShutdownCtx)(h)
	h = httpx.RecoverMiddleware(deps.Logger)(h)
	return h
}

func newRouter(deps Dependencies) (*Router, Dependencies) {
	if deps.Clock == nil {
		deps.Clock = ports.RealClock{}
	}
	if deps.Metrics == nil {
		deps.Metrics = httpx.NewMetrics(nil)
	}
	deps.Metrics.SetBuildInfo(deps.Version, deps.Commit)
	if deps.Sessions != nil && deps.Orchestration != nil {
		deps.Sessions.SetSpawnAttacher(deps.Orchestration)
	}
	if deps.Content != nil {
		if deps.Messaging != nil {
			deps.Messaging.SetContentService(deps.Content)
			deps.Content.SetThreadReadChecker(deps.Messaging.CanReadThread)
		}
		if deps.Orchestration != nil {
			deps.Orchestration.SetContentService(deps.Content)
		}
	}
	wireRouterEphemeral(deps)
	if deps.Conduct != nil {
		if deps.Messaging != nil {
			deps.Messaging.SetConductRepository(deps.Conduct)
		}
		if deps.Orchestration != nil {
			deps.Orchestration.SetConductRepository(deps.Conduct)
		}
	}
	if deps.Incidents != nil && deps.Orchestration != nil {
		deps.Orchestration.SetIncidentService(deps.Incidents)
	}
	if deps.Logger != nil {
		if deps.Messaging != nil {
			deps.Messaging.SetLogger(deps.Logger)
		}
		if deps.Orchestration != nil {
			deps.Orchestration.SetLogger(deps.Logger)
		}
	}
	r := &Router{
		deps:              deps,
		mux:               http.NewServeMux(),
		passkeys:          authhttp.NewPasskeyCeremonyStore(deps.Ephemeral),
		telemetry:         httpx.NewUITelemetryCollector(deps.Clock.Now().UTC()),
		functionalMetrics: httpx.NewFunctionalMetricsTracker(),
		thumbCache:        newThumbnailCache(deps),
		presence:          httpx.NewUserPresenceTracker(),
		ipLimiter:         httpx.NewIPRateLimiter(deps.Ephemeral, deps.Clock),
	}
	r.registerRoutes()
	return r, deps
}

func newThumbnailCache(deps Dependencies) *httpx.ThumbnailCache {
	cache := httpx.NewThumbnailCache(httpx.DefaultThumbCacheMaxBytes, httpx.DefaultThumbCacheMaxEntries)
	if deps.ThumbnailCacheDir != "" {
		cache.SetDiskDir(deps.ThumbnailCacheDir)
	}
	return cache
}

type probeResponseWriter struct {
	header http.Header
	status int
}

func (p *probeResponseWriter) Header() http.Header { return p.header }

func (p *probeResponseWriter) Write(b []byte) (int, error) { return len(b), nil }

func (p *probeResponseWriter) WriteHeader(code int) { p.status = code }

func (rt *Router) serveMuxWithJSONErrors(w http.ResponseWriter, r *http.Request) {
	h, pattern := rt.mux.Handler(r)
	if pattern != "" {
		httpx.RecordRoutePattern(w, pattern)
		rt.serveOpenRoute(w, r, pattern)
		return
	}
	probe := &probeResponseWriter{header: make(http.Header), status: http.StatusNotFound}
	h.ServeHTTP(probe, r)
	if probe.status == http.StatusMethodNotAllowed {
		if allow := probe.header.Get("Allow"); allow != "" {
			w.Header().Set("Allow", allow)
		}
		httpx.WriteError(w, r, rt.deps.Logger, domain.NewRefusal(
			http.StatusMethodNotAllowed,
			apiv3.CodeMethodNotAllowed,
			"HTTP method is not allowed for this endpoint.",
			"Check the Allow header and use a supported HTTP method.",
		))
		return
	}
	rt.handleAPINotFound(w, r)
}

func (rt *Router) rateLimiter() *httpx.IPRateLimiter {
	if rt.ipLimiter == nil {
		rt.ipLimiter = httpx.NewIPRateLimiter(rt.deps.Ephemeral, rt.deps.Clock)
	}
	return rt.ipLimiter
}

func (rt *Router) registerRoutes() {
	// Probes and observability
	rt.mux.HandleFunc("GET /healthz", rt.handleHealthz)
	rt.mux.HandleFunc("GET /readyz", rt.handleReadyz)
	rt.mux.Handle("GET /metrics", rt.deps.Metrics)
	rt.mux.HandleFunc("GET /api/v3/health", rt.handleAPIHealth)

	rt.machinesHandler = machineshttp.Register(rt.mux, machineshttp.Deps{
		Clock:              rt.deps.Clock,
		Logger:             rt.deps.Logger,
		Ephemeral:          rt.deps.Ephemeral,
		EventBus:           rt.deps.EventBus,
		DBReady:            rt.deps.DBReady,
		Machines:           rt.deps.Machines,
		Enrollment:         rt.deps.Enrollment,
		Reads:              rt.reads(),
		RateLimiter:        rt.rateLimiter(),
		PublishedPublicKey: rt.publishedPublicKey,
		LoadAccountMarks:   rt.loadMachineAccountMarks,
		LoadProjectIndex:   rt.loadProjectIndex,
		LoadSessionSpaces:  rt.loadSessionSpaces,
		HasOrchestration:   rt.deps.Orchestration != nil,
		MachineLoad:        rt.deps.MachineLoad,

		LoadLaunchConsentRequests: rt.loadLaunchConsentRequests(),
	})

	var filterReadable func(ctx context.Context, actor domain.Actor, minID int64, threadIDs []int64) (map[int64]bool, error)
	if rt.deps.Content != nil {
		filterReadable = rt.deps.Content.FilterReadableThreadIDs
	}
	var listSessionProjectRows func(ctx context.Context, sessionIDs []int64) ([]httpx.SessionProjectRow, error)
	if rt.deps.UI != nil {
		listSessionProjectRows = rt.listSessionProjectRowsForSession
	}
	var getOwnerCreditStates func(ctx context.Context, ownerUserID int64, inputs []sessionhttp.DeliverySessionCreditInput, installations []domain.Installation) (map[int64]domain.DeliverySessionState, error)
	if rt.deps.Orchestration != nil {
		getOwnerCreditStates = rt.getOwnerCreditStates
	}
	var authorizeThreadRead func(ctx context.Context, actor domain.Actor, threadID int64) error
	if rt.deps.Messaging != nil {
		authorizeThreadRead = rt.deps.Messaging.AuthorizeThreadRead
	}
	// Before the session routes: session welcome/served-welcome use orchestrationHandler callbacks.
	rt.registerOrchestrationRoutes()
	// Before the session routes: they take a method value of the messaging handler.
	rt.registerMessagingRoutes()
	sessionhttp.Register(rt.mux, sessionhttp.Deps{
		Clock:                             rt.deps.Clock,
		Location:                          rt.deps.Location,
		Logger:                            rt.deps.Logger,
		DBReady:                           rt.deps.DBReady,
		Ephemeral:                         rt.deps.Ephemeral,
		EventBus:                          rt.deps.EventBus,
		HasOrchestration:                  rt.deps.Orchestration != nil,
		Sessions:                          rt.deps.Sessions,
		Reads:                             rt.reads(),
		PublishSessionTeamUIEventAsync:    rt.publishSessionTeamUIEventAsync,
		LaunchInstruction:                 rt.launchInstruction,
		ResolveSessionPathID:              rt.resolveSessionPathID,
		LoadProjectIndex:                  rt.loadProjectIndex,
		LoadSessionSpaces:                 rt.loadSessionSpaces,
		ListSessionProjectRows:            listSessionProjectRows,
		AuthorizeThreadRead:               authorizeThreadRead,
		ListVisibleThreadIDs:              rt.messagingHandler.ListVisibleThreadIDs,
		FilterReadableThreadIDs:           filterReadable,
		CanSpawnToolOnMachine:             rt.canSpawnToolOnMachine,
		VisibleWorkingThreads:             rt.messagingHandler.VisibleWorkingThreadsJSON,
		BuildAutoHandoffPayload:           rt.buildAutoHandoffPayload,
		GetOwnerCreditAndSuspensionStates: getOwnerCreditStates,
		PulseForeignSessionsVisible:       rt.pulseForeignSessionsVisible,
		ComputeUsageSubscriptions:         rt.ui().ComputeUsageSubscriptions,
	})

	rt.registerAuthRoutes()
	rt.contentHandler = contenthttp.Register(rt.mux, contenthttp.Deps{
		Clock:                      rt.deps.Clock,
		Logger:                     rt.deps.Logger,
		DBReady:                    rt.deps.DBReady,
		Ephemeral:                  rt.deps.Ephemeral,
		EventBus:                   rt.deps.EventBus,
		PublicURL:                  rt.deps.PublicURL,
		ThumbCache:                 rt.thumbCache,
		Content:                    rt.deps.Content,
		Reads:                      rt.reads(),
		LoadVisibleThread:          rt.loadVisibleThreadForContent,
		EnsureHumanAgent:           rt.ensureHumanAgent,
		LookupHumanDisplayName:     rt.lookupHumanDisplayName,
		PublishThreadMessageWakeup: rt.publishThreadMessageWakeup,
		WakeHibernatedThread:       rt.wakeHibernatedThread,
		WakeHibernatedLine:         rt.wakeHibernatedLine,
		ListGuestMessageMeta:       rt.listGuestMessageMeta,
		LoadDeckReaders:            rt.loadDeckReaders,
	})
	projectshttp.Register(rt.mux, rt.deps.Projects, rt.reads(), rt.deps.Logger, rt.deps.EventBus)
	rt.registerUIRoutes()
	rt.registerObjectActionRoutes()
	rt.messagingHandler.RegisterThreadEntryMandateRoutes(rt.mux)
	incidentshttp.Register(rt.mux, rt.deps.Incidents, rt.deps.Clock, rt.deps.Logger)
	memoryhttp.Register(rt.mux, rt.deps.Memory, rt.deps.MemorySearch, rt.reads(), rt.deps.Logger)
	rt.registerCommandUsageRoutes()
	rt.registerStaticRoutes()
}

func (rt *Router) registerAuthRoutes() {
	authhttp.Register(rt.mux, authhttp.Deps{
		Version:           rt.deps.Version,
		Commit:            rt.deps.Commit,
		UnknownMigrations: rt.deps.UnknownMigrations,
		Clock:             rt.deps.Clock,
		Logger:            rt.deps.Logger,
		Metrics:           rt.deps.Metrics,
		Telemetry:         rt.telemetry,
		FunctionalMetrics: rt.functionalMetrics,
		Auth:              rt.deps.Auth,
		Conduct:           rt.deps.Conduct,
		RateLimiter:       rt.rateLimiter(),
		Passkeys:          rt.passkeys,
		BinariesDir:       rt.deps.BinariesDir,
		PasskeyRPID:       rt.deps.PasskeyRPID,
		PasskeyOrigin:     rt.deps.PasskeyOrigin,
		PublicURL:         rt.deps.PublicURL,
		QueryCommandUsage: rt.queryCommandUsage,
		UpdateStatus:      rt.deps.UpdateStatus,
	})
}

type healthzResponseJSON struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

func (rt *Router) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	ver := strings.TrimSpace(rt.deps.Version)
	if ver == "" {
		ver = "dev"
	}
	commit := strings.TrimSpace(rt.deps.Commit)
	if commit == "" {
		commit = "dev"
	}
	httpx.WriteJSON(w, http.StatusOK, healthzResponseJSON{
		Status:  "ok",
		Version: ver,
		Commit:  commit,
	})
}

type readyzResponseJSON struct {
	Status string `json:"status"`
}

func (rt *Router) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if rt.deps.ReadyCheck != nil {
		if err := rt.deps.ReadyCheck(r.Context()); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, readyzResponseJSON{
				Status: "degraded",
			})
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, readyzResponseJSON{Status: "ok"})
}

type apiHealthResponseJSON struct {
	Status         domain.HealthStatus `json:"status"`
	ServerTime     string              `json:"server_time"`
	Version        string              `json:"version"`
	CanWrite       bool                `json:"can_write"`
	FakeClock      bool                `json:"fake_clock"`
	WriteCheckedAt string              `json:"write_checked_at"`
	WriteError     *string             `json:"write_error"`
	NotCovered     []string            `json:"not_covered"`
}

func (rt *Router) handleAPIHealth(w http.ResponseWriter, r *http.Request) {
	deep := r.URL.Query().Get("deep") == "true" || r.URL.Query().Get("deep") == "1"
	if deep && rt.deps.Auth != nil {
		actor, err := rt.deps.Auth.ResolveActor(r.Context(), extractCredentials(r))
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		if !actor.IsAuthenticated() {
			httpx.WriteError(w, r, rt.deps.Logger, domain.Unauthorized(
				apiv3.CodeMissingToken,
				"Operator authentication is required for deep health probes.",
				"Sign in as the platform administrator.",
			))
			return
		}
		if !actor.CanAdmin() {
			httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
				apiv3.CodeNotOperator,
				"Operator privileges are required for deep health probes.",
				"Authenticate as a platform operator and retry.",
			))
			return
		}
	}

	now := rt.deps.Clock.Now().UTC()
	status := domain.HealthStatusOK
	httpStatus := http.StatusOK
	if deep && rt.deps.ReadyCheck != nil {
		if err := rt.deps.ReadyCheck(r.Context()); err != nil {
			status = domain.HealthStatusDegraded
			httpStatus = http.StatusServiceUnavailable
		}
	}
	canWrite, writeCheckedAt, writeErrStr := rt.probeDBWrite(r.Context(), now, deep)
	if !canWrite {
		status = domain.HealthStatusDegraded
		httpStatus = http.StatusServiceUnavailable
	}
	ver := rt.deps.Version
	if ver == "" {
		ver = "dev"
	}
	nowStr := now.Format(time.RFC3339Nano)
	checkedAtStr := writeCheckedAt.UTC().Format(time.RFC3339Nano)
	var writeErr *string
	if !canWrite {
		if writeErrStr != "" {
			writeErr = &writeErrStr
		} else {
			writeErr = httpx.PtrOf("readiness check failed")
		}
	}
	httpx.WriteJSON(w, httpStatus, apiHealthResponseJSON{
		Status:         status,
		ServerTime:     nowStr,
		Version:        ver,
		CanWrite:       canWrite,
		FakeClock:      false,
		WriteCheckedAt: checkedAtStr,
		WriteError:     writeErr,
		NotCovered: []string{
			"transport: server socket, port, firewall (the probe answers from inside the process)",
			"business routes (sessions, threads, messages, authentication)",
			"external connectors and remote machines",
			"long-running background workers",
		},
	})
}

func (rt *Router) canSpawnToolOnMachine(ctx context.Context, ownerUserID int64) func(machineID int64, agentType string) bool {
	if rt.deps.Orchestration == nil {
		return func(int64, string) bool { return false }
	}
	spawnableByMachine, sErr := rt.deps.Orchestration.SpawnableInstallationsByOwner(ctx, ownerUserID)
	if sErr != nil && rt.deps.Logger != nil {
		rt.deps.Logger.ErrorContext(ctx, "load spawnable installations for candidates failed", "error", sErr, "user_id", ownerUserID)
	}
	return func(machineID int64, agentType string) bool {
		return orchestrationapp.CanSpawnToolOnMachine(agentType, spawnableByMachine[machineID])
	}
}

func (rt *Router) verifyThreadLaunchAccess(ctx context.Context, actor domain.Actor, threadID int64) error {
	if threadID <= 0 {
		return nil
	}
	if rt.deps.Messaging != nil {
		if _, err := rt.deps.Messaging.GetThread(ctx, actor, threadID); err != nil {
			return err
		}
		return nil
	}
	if rt.deps.DBReady && actor.UserID > 0 {
		if _, err := rt.loadVisibleThread(ctx, actor.UserID, threadID); err != nil {
			return err
		}
	}
	return nil
}

func (rt *Router) recordRepoApprovalRefusal(ctx context.Context, actor domain.Actor, machine, tool, repo, cwd string, err error) {
	if rt.machinesHandler == nil {
		return
	}
	rt.machinesHandler.RecordRepositoryApprovalRefusal(ctx, actor, machine, tool, repo, cwd, err)
}

func (rt *Router) isNewcomerGuideActive(ctx context.Context, actor domain.Actor) bool {
	if rt.deps.UI == nil || actor.Kind == domain.ActorSession {
		return false
	}
	data, err := rt.deps.UI.GetForYou(ctx, actor)
	return err == nil && data.Guide != nil
}

func (rt *Router) launchInstruction(ctx context.Context, launch sessionports.WelcomeLaunchAction) string {
	if rt.orchestrationHandler == nil {
		return ""
	}
	return rt.orchestrationHandler.LaunchInstruction(ctx, orchestrationhttp.LaunchActionInput{
		ActionID:        launch.ActionID,
		RequesterHandle: launch.RequesterHandle,
		OriginThreadID:  launch.OriginThreadID,
		Parameters:      launch.Parameters,
	})
}

func (rt *Router) registerOrchestrationRoutes() {
	rt.orchestrationHandler = orchestrationhttp.Register(rt.mux, orchestrationhttp.Deps{
		Clock:                          rt.deps.Clock,
		Logger:                         rt.deps.Logger,
		DBReady:                        rt.deps.DBReady,
		Location:                       rt.deps.Location,
		Orchestration:                  rt.deps.Orchestration,
		Reads:                          rt.reads(),
		VerifyThreadLaunchAccess:       rt.verifyThreadLaunchAccess,
		RecordRepoApprovalRefusal:      rt.recordRepoApprovalRefusal,
		IsNewcomerGuideActive:          rt.isNewcomerGuideActive,
		LoadSessionSpaces:              rt.loadSessionSpaces,
		PublishSessionTeamUIEventAsync: rt.publishSessionTeamUIEventAsync,
		PublishedPublicKey:             rt.publishedPublicKey,
		ServedVersionForMachine:        rt.servedVersionForMachine,
		LaunchMachineFacts:             rt.machinesHandler.LaunchMachineFacts,
	})
}

func (rt *Router) getOwnerCreditStates(
	ctx context.Context,
	ownerUserID int64,
	inputs []sessionhttp.DeliverySessionCreditInput,
	installations []domain.Installation,
) (map[int64]domain.DeliverySessionState, error) {
	converted := make([]orchestrationports.DeliverySessionCreditInput, len(inputs))
	for i, in := range inputs {
		converted[i] = orchestrationports.DeliverySessionCreditInput{
			SessionID:      in.SessionID,
			MachineID:      in.MachineID,
			Adapter:        in.Adapter,
			AgentType:      in.AgentType,
			Model:          in.Model,
			ToolAccountID:  in.ToolAccountID,
			InstallationID: in.InstallationID,
		}
	}
	return rt.deps.Orchestration.GetOwnerCreditAndSuspensionStates(ctx, ownerUserID, converted, installations)
}

func (rt *Router) resolveSessionPathID(ctx context.Context, actor domain.Actor, raw string) (int64, error) {
	if rt.orchestrationHandler != nil {
		return rt.orchestrationHandler.ResolveSessionPathID(ctx, actor, raw)
	}
	return orchestrationhttp.NewHandler(orchestrationhttp.Deps{
		DBReady:       rt.deps.DBReady,
		Orchestration: rt.deps.Orchestration,
	}).ResolveSessionPathID(ctx, actor, raw)
}

func (rt *Router) loadVisibleThreadForContent(ctx context.Context, userID, threadID int64) (domain.ThreadSummary, error) {
	t, err := rt.loadVisibleThread(ctx, userID, threadID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	return domain.ThreadSummary{
		ID:          t.ID,
		OwnerUserID: t.OwnerUserID,
		TeamID:      t.TeamID,
		Subject:     t.Subject,
		State:       t.State,
	}, nil
}

func (rt *Router) listGuestMessageMeta(ctx context.Context, messageIDs []int64) ([]contenthttp.GuestMessageMetaRow, error) {
	if rt.deps.Sessions == nil {
		return nil, nil
	}
	rows, err := rt.deps.Sessions.ListGuestMessageMeta(ctx, messageIDs)
	if err != nil {
		return nil, err
	}
	out := make([]contenthttp.GuestMessageMetaRow, len(rows))
	for i, r := range rows {
		out[i] = contenthttp.GuestMessageMetaRow{
			ID:              r.ID,
			Kind:            r.Kind,
			Event:           r.Event,
			EventData:       r.EventData,
			AgentType:       r.AgentType,
			AgentName:       r.AgentName,
			UserDisplayName: r.UserDisplayName,
		}
	}
	return out, nil
}

func (rt *Router) loadMachineAccountMarks(ctx context.Context, ownerUserID int64) (map[int64]machineshttp.AccountMarks, error) {
	marks, err := rt.loadAccountMarks(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]machineshttp.AccountMarks, len(marks))
	for id, m := range marks {
		out[id] = machineshttp.AccountMarks{ZDR: m.ZDR, Supervised: m.Supervised}
	}
	return out, nil
}

func (rt *Router) listSessionProjectRowsForSession(ctx context.Context, sessionIDs []int64) ([]httpx.SessionProjectRow, error) {
	rows, err := rt.deps.UI.ListSessionProjectRows(ctx, sessionIDs)
	if err != nil {
		return nil, err
	}
	return uihttp.ToHTTPXSessionProjectRows(rows), nil
}

func (rt *Router) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteAPINotFound(w, r, rt.deps.Logger)
}

// loadLaunchConsentRequests is nil on a router without the UI service.
func (rt *Router) loadLaunchConsentRequests() func(context.Context, int64) (map[int64]*apiv3.LaunchConsentRequest, error) {
	if rt.deps.UI == nil {
		return nil
	}
	return rt.deps.UI.LaunchConsentRequests
}
