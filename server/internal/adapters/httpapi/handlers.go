package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	toolaccountshttp "odea/server/internal/adapters/httpapi/toolaccounts"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	messaginghttp "odea/server/internal/adapters/httpapi/messaging"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	handoffapp "odea/server/internal/app/handoff"
	incidentsapp "odea/server/internal/app/incidents"
	launchapp "odea/server/internal/app/launch"
	machinesapp "odea/server/internal/app/machines"
	memoryapp "odea/server/internal/app/memory"
	messagingapp "odea/server/internal/app/messaging"
	projectsapp "odea/server/internal/app/projects"
	runtimeapp "odea/server/internal/app/runtime"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/app/shared"
	structuresapp "odea/server/internal/app/structures"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	machinesports "odea/server/internal/ports/machines"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// EphemeralStore is the volatile state the HTTP adapter and the services it
// wires need.
type EphemeralStore interface {
	ports.PresenceStore
	ports.RateLimitStore
	ports.KVStore
}

// Dependencies groups all services and infrastructure hooks needed by the HTTP router.
type Dependencies struct {
	Version string
	Commit  string
	// UnknownMigrations: recorded in the database, unknown to this build.
	UnknownMigrations []string
	Clock             ports.Clock
	Location          *time.Location // instance time zone (nil: UTC)
	Logger            *slog.Logger
	Metrics           *httpx.Metrics
	ReadyCheck        func(ctx context.Context) error
	ShutdownCtx       context.Context

	DBReady          bool // a database backs the instance
	Auth             *authapp.Service
	Enrollment       *machinesapp.EnrollmentService
	Machines         *machinesapp.Service
	Sessions         *sessionapp.Service
	Messaging        *messagingapp.Service
	Content          *contentapp.Service
	Launches         *launchapp.Service
	Handoffs         *handoffapp.Service
	Runtime          *runtimeapp.Service
	Projects         *projectsapp.Service
	UI               *uiapp.Service
	Incidents        *incidentsapp.Service
	Memory           *memoryapp.Service
	MemorySearch     *memoryapp.Search
	Structures       *structuresapp.Service
	Agreements       *structuresapp.AgreementDesk
	Conduct          ports.ConductRepository
	CommandUsage     ports.CommandUsageRepository
	UpdateStatus     func(ctx context.Context) (domain.UpdateStatus, error)
	MachineLoad      machinesports.MachineLoadRepository
	PublicAgentNames ports.PublicAgentNameResolver
	TeamContexts     ports.TeamContextRepository
	EventBus         ports.EventBus
	Ephemeral        EphemeralStore

	SSEHeartbeatInterval time.Duration
	// AutoAnswerNotBefore is the worker's earliest automatic departure.
	AutoAnswerNotBefore time.Time
	StaticDir           string
	BinariesDir         string
	ThumbnailCacheDir   string
	PasskeyRPID         string
	PasskeyOrigin       string
	PublicURL           string // public address handed to guests; same option as PasskeyOrigin
	SecretKeyState      domain.ContentKeyState
	TimezoneExplicit    bool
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

func (a uiReadAdapter) RepoColors(ctx context.Context, userID int64) map[string]httpx.RepoColor {
	out := make(map[string]httpx.RepoColor)
	rows, err := a.ListRepoColorSlots(ctx, userID)
	if err != nil {
		return out
	}
	for _, row := range rows {
		c := httpx.RepoColor{Slot: row.Slot}
		if row.Color != nil && *row.Color != "" {
			c.Color = row.Color
		}
		out[row.Repo] = c
	}
	return out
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
			return uihttp.ThreadContextsFromApp(ui.LoadThreadContexts(ctx, userID, threadIDs))
		}
		rd.LoadContextsWith = func(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex, idxErr error) map[int64]httpx.ThreadContext {
			return uihttp.ThreadContextsFromApp(ui.LoadThreadContextsWith(ctx, userID, threadIDs, idx, idxErr))
		}
	}
	if rt.deps.Sessions != nil {
		rd.Sessions = sessionReadAdapter{svc: rt.deps.Sessions}
	}
	if rt.deps.Launches != nil {
		rd.ToolAccounts = rt.toolAccounts()
	}
	return rd
}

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
	return authports.NewAuthCredentials(string(c.MachineToken), c.SessionRef, c.SessionSecret, string(c.InterfaceCookie),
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
		HasOrchestration:        rt.deps.Launches != nil,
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
		ListWaitingAgreements:   rt.deps.Agreements.ListWaitingAgreements,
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

func (rt *Router) uiDeps() uihttp.Deps {
	clk := rt.deps.Clock
	if clk == nil {
		clk = ports.RealClock{}
	}
	d := uihttp.Deps{
		Version:               rt.deps.Version,
		Clock:                 clk,
		Location:              rt.deps.Location,
		Logger:                rt.deps.Logger,
		Metrics:               rt.deps.Metrics,
		Telemetry:             rt.telemetry,
		Presence:              rt.presence,
		ThumbCache:            rt.thumbCache,
		DBReady:               rt.deps.DBReady,
		HasProjects:           rt.deps.Projects != nil,
		HasOrchestration:      rt.deps.Launches != nil,
		HasMessaging:          rt.deps.Messaging != nil,
		SSEHeartbeatInterval:  rt.deps.SSEHeartbeatInterval,
		AutoAnswerNotBefore:   rt.deps.AutoAnswerNotBefore,
		BinariesDir:           rt.deps.BinariesDir,
		PasskeyRPID:           rt.deps.PasskeyRPID,
		PublicURL:             rt.deps.PublicURL,
		UI:                    rt.deps.UI,
		Ephemeral:             rt.deps.Ephemeral,
		EventBus:              rt.deps.EventBus,
		Reads:                 rt.reads(),
		StaticAssetVersion:    rt.staticAssetVersion,
		ListStaticStylesheets: rt.listStaticStylesheets,
		ListStaticModules:     rt.listStaticModules,
		ListWaitingAgreements: rt.deps.Agreements.ListWaitingAgreements,
		LoadForYouProjectAlerts: func(ctx context.Context, actor domain.Actor, fallback []uiports.UIProjectAlert) []httpx.ForYouProjectAlertJSON {
			var lookup projectshttp.UIForYouAlertsLookup
			if rt.deps.UI != nil {
				lookup = uiProjectAlertsAdapter{svc: rt.deps.UI}
			}
			return projectshttp.LoadForYouProjectAlerts(ctx, rt.deps.Projects, lookup, actor, toProjectsUIAlerts(fallback))
		},
		LookupDeckActor:         rt.lookupDeckActor,
		LoadThreadForDeckAction: rt.loadThreadForDeckAction,
	}
	if rt.deps.Content != nil {
		adapter := uiContentAdapter{svc: rt.deps.Content, reads: rt.reads()}
		d.Content = adapter
		d.ContentActions = adapter
	}
	rt.wireUIAuthDeps(&d)
	rt.wireUIMessagingDeps(&d)
	rt.wireUIOrchestrationDeps(&d)
	if rt.deps.Machines != nil {
		d.ToolUpdates = rt.deps.Machines
		d.ActiveMajors = rt.deps.Machines
	}
	if rt.machinesHandler != nil {
		d.LoadForYouUnapprovedRepositories = rt.machinesHandler.LoadForYouUnapprovedRepositories
	}
	if rt.structuresHandler != nil {
		d.LoadForYouStructureRequests = func(ctx context.Context, ownerUserID int64) ([]httpx.ForYouStructureRequestJSON, []apiv3.UnreadPart) {
			cards, err := rt.structuresHandler.LoadForYouStructureRequests(ctx, ownerUserID)
			unread := shared.NewUnreadParts(rt.deps.Logger)
			unread.Read(ctx, apiv3.UnreadPartStructureRequests, err)
			return cards, unread.List()
		}
	}
	if rt.messagingHandler != nil {
		d.ComputeThreadsWorkingState = rt.messagingHandler.ComputeThreadsWorkingState
	}
	if rt.deps.Launches != nil {
		d.OpenSessionsByAccount = rt.toolAccounts().OpenSessionsByAccount
	}
	if rt.deps.Sessions != nil {
		d.ChangeSessionRole = func(ctx context.Context, actor domain.Actor, sessionID int64, role string) (string, string, error) {
			detail, err := rt.deps.Sessions.ChangeRole(ctx, actor, sessionID, role)
			return detail.Code, detail.Role, err
		}
		d.ListSessionTakeovers = rt.deps.Sessions.ListSessionTakeoversByCode
		d.ListSessionShades = rt.deps.Sessions.ListSessionShadesByCode
		d.GetPlanTokenTotals = func(ctx context.Context, ownerUserID int64, now time.Time) ([]httpx.PlanTokenTotal, time.Time, error) {
			totals, start, err := rt.deps.Sessions.GetPlanTokenTotals(ctx, ownerUserID, now)
			if err != nil {
				return nil, start, err
			}
			return toHTTPXPlanTokenTotals(totals), start, nil
		}
		d.GetOwnerKeyUsage = rt.deps.Sessions.GetOwnerKeyUsage
		d.GetOwnerAccountUsageSummary = func(ctx context.Context, ownerUserID int64, now time.Time) httpx.OwnerAccountUsageSummary {
			sum, err := rt.deps.Sessions.GetOwnerAccountUsageSummary(ctx, ownerUserID, now)
			if !shared.NewUnreadParts(rt.deps.Logger).Read(ctx, apiv3.UnreadPartAccountUsage, err) {
				return httpx.OwnerAccountUsageSummary{Unreadable: true}
			}
			return toHTTPXUsageSummary(sum)
		}
	}
	return d
}

func (rt *Router) ui() *uihttp.Handler {
	if rt.uiHandler != nil {
		return rt.uiHandler
	}
	return uihttp.NewHandler(rt.uiDeps())
}

func (rt *Router) loadDeckReaders(ctx context.Context, userID int64, deckIDs []int64) (map[int64]domain.DeckReader, error) {
	return rt.ui().LoadDeckReaders(ctx, userID, deckIDs)
}

func (rt *Router) registerUIRoutes() {
	rt.uiHandler = uihttp.Register(rt.mux, rt.uiDeps())
	rt.mux.HandleFunc("POST /api/v3/ui/message", rt.messagingHandler.HandleUIPostMessage)
	rt.mux.HandleFunc("DELETE /api/v3/ui/threads/{thread_id}/documents/{document_id}", rt.contentHandler.HandleArchiveDocument)
	rt.mux.HandleFunc("DELETE /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}", rt.contentHandler.HandleArchiveAttachment)
}

func (rt *Router) registerObjectActionRoutes() {
	rt.mux.HandleFunc("GET /api/v3/requests/{message_id}", rt.messagingHandler.HandleGetRequest)
	rt.mux.HandleFunc("GET /api/v3/ui/requests/{message_id}", rt.messagingHandler.HandleGetRequest)

	rt.mux.HandleFunc("POST /api/v3/threads/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)
	rt.mux.HandleFunc("PATCH /api/v3/threads/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)

	for _, prefix := range []string{"/api/v3/threads", "/api/v3/ui/threads"} {
		rt.mux.HandleFunc("PATCH "+prefix+"/{thread_id}", rt.messagingHandler.HandleRenameThread)
		rt.mux.HandleFunc("PUT "+prefix+"/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/goal/confirm", rt.messagingHandler.HandleConfirmThreadGoal)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/decisions", rt.messagingHandler.HandleCreateDecision)

		rt.mux.HandleFunc("DELETE "+prefix+"/{thread_id}/messages/{message_id}", rt.messagingHandler.HandleDeleteOrHideMessage)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/messages/{message_id}/hide", rt.messagingHandler.HandleHideMessage)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/messages/{message_id}/unhide", rt.messagingHandler.HandleUnhideMessage)

		rt.mux.HandleFunc("GET "+prefix+"/{thread_id}/blocks/{block_id}", rt.contentHandler.HandleGetBlock)

		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/attachments/{attachment_id}/archive", rt.contentHandler.HandleArchiveAttachment)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/attachments/{attachment_id}/restore", rt.contentHandler.HandleRestoreAttachment)
	}

	rt.mux.HandleFunc("PATCH /api/v3/threads/{thread_id}/blocks/{block_id}", rt.contentHandler.HandlePatchAgentBlock)
	rt.mux.HandleFunc("PATCH /api/v3/ui/threads/{thread_id}/blocks/{block_id}", rt.contentHandler.HandlePatchBlock)

	rt.mux.HandleFunc("PUT /api/v3/threads/{thread_id}/access", rt.messagingHandler.HandleSetThreadAccess)
}

func (rt *Router) requireUIOperator(r *http.Request) (domain.Actor, error) {
	return httpx.RequireUIOperator(r)
}

func (rt *Router) ensureHumanAgent(ctx context.Context, actor domain.Actor) (int64, string, error) {
	return rt.ui().EnsureHumanAgent(ctx, actor)
}

func (rt *Router) lookupDeckActor(ctx context.Context, actor domain.Actor) (int64, *int64, string, error) {
	return contenthttp.LookupDeckActor(ctx, actor, rt.ensureHumanAgent, rt.lookupHumanDisplayName)
}

func (rt *Router) loadThreadForDeckAction(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error) {
	return contenthttp.LoadThreadForDeckAction(ctx, actor, threadID, requireOpen, rt.loadVisibleThreadForContent, rt.deps.Content)
}

func (rt *Router) loadVisibleThread(ctx context.Context, userID, threadID int64) (uihttp.ThreadMeta, error) {
	return rt.ui().LoadVisibleThread(ctx, userID, threadID)
}

func (rt *Router) wakeHibernatedThread(ctx context.Context, threadID int64) {
	rt.ui().WakeHibernatedThread(ctx, threadID)
}

func (rt *Router) wakeHibernatedLine(ctx context.Context, threadID, sessionID int64) {
	rt.ui().WakeHibernatedLine(ctx, threadID, sessionID)
}

func (rt *Router) publishThreadMessageWakeup(ctx context.Context, threadID, messageID int64, kind string) {
	rt.ui().PublishThreadMessageWakeup(ctx, threadID, messageID, kind)
}

func (rt *Router) publishedPublicKey() string { return rt.ui().PublishedPublicKey() }
func (rt *Router) servedVersionForMachine(name string) string {
	return rt.ui().ServedVersionForMachine(name)
}
func (rt *Router) loadAccountMarks(ctx context.Context, uid int64) (map[int64]uiports.AccountMarks, error) {
	return rt.ui().LoadAccountMarks(ctx, uid)
}
func (rt *Router) loadProjectIndex(ctx context.Context, uid int64) (*domain.ProjectIndex, error) {
	return rt.ui().LoadProjectIndex(ctx, uid)
}
func (rt *Router) loadSessionSpaces(ctx context.Context, uid int64, sids []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	return rt.ui().LoadSessionSpaces(ctx, uid, sids)
}
func (rt *Router) pulseForeignSessionsVisible(ctx context.Context, uid int64, sids []int64, mode string) map[int64]bool {
	return rt.ui().PulseForeignSessionsVisible(ctx, uid, sids, mode)
}
func (rt *Router) buildAutoHandoffPayload(ctx context.Context, uid int64) (*httpx.AutoHandoffSettingsResponse, error) {
	return rt.ui().BuildAutoHandoffPayload(ctx, uid)
}
func (rt *Router) publishSessionTeamUIEventAsync(ctx context.Context, sids []int64, ev domain.LiveEvent) {
	rt.ui().PublishSessionTeamUIEventAsync(ctx, sids, ev)
}
func (rt *Router) publishUIEvent(ctx context.Context, tid int64, live domain.LiveEvent) {
	rt.ui().PublishUIEvent(ctx, tid, live)
}

func (rt *Router) serveOpenRoute(writer http.ResponseWriter, request *http.Request, pattern string) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if refusal := actor.AccountKind.AreaRefusal(httpx.AccountAreaOf(pattern)); refusal != nil {
		httpx.WriteError(writer, request, rt.deps.Logger, refusal)
		return
	}
	rt.contentHandler.ServeThreadItem(rt.mux, writer, request)
}

func (rt *Router) toolAccounts() *toolaccountsapp.Service {
	if rt.deps.Launches == nil {
		return nil
	}
	return rt.deps.Launches.ToolAccounts()
}

func (rt *Router) registerToolAccountRoutes() {
	toolaccountshttp.Register(rt.mux, toolaccountshttp.Deps{
		Clock:                   rt.deps.Clock,
		Logger:                  rt.deps.Logger,
		DBReady:                 rt.deps.DBReady,
		Location:                rt.deps.Location,
		ToolAccounts:            rt.toolAccounts(),
		Reads:                   rt.reads(),
		LoadSessionSpaces:       rt.loadSessionSpaces,
		PublishedPublicKey:      rt.publishedPublicKey,
		ServedVersionForMachine: rt.servedVersionForMachine,
	})
}
