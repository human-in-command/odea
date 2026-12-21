package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	incidentsapp "odea/server/internal/app/incidents"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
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
	Auth             *app.AuthService
	Enrollment       *app.EnrollmentService
	Machines         *app.MachineService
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

const (
	healthWriteProbeTTL       = 60 * time.Second
	setupIPRateLimitMax       = 20
	setupIPRateLimitWindow    = time.Minute
	enrollRequestIPRateLimit  = 60
	enrollRequestIPRateWindow = time.Minute
	enrollTokenIPRateLimit    = 60
	enrollTokenIPRateWindow   = time.Minute
)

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

type authRefusalEntryJSON struct {
	Reason   string `json:"reason"`
	Subject  string `json:"subject"`
	SourceIP string `json:"source_ip"`
	FirstAt  string `json:"first_at"`
	LastAt   string `json:"last_at"`
	Count    int    `json:"count"`
}

type adminRefusalsResponseJSON struct {
	Items      []authRefusalEntryJSON `json:"items"`
	Total      int64                  `json:"total"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}

func (rt *Router) handleAdminRefusals(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := httpx.QueryInt(r, "limit", 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	offset := 0
	if rawAfter := strings.TrimSpace(r.URL.Query().Get("after")); rawAfter != "" {
		if parsed, err := strconv.Atoi(rawAfter); err == nil && parsed > 0 {
			offset = parsed
		}
	}

	items := make([]authRefusalEntryJSON, 0)
	var total int64
	if rt.deps.Auth != nil {
		rows, count, err := rt.deps.Auth.ListAuthRefusals(r.Context(), limit, offset)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		total = count
		for _, row := range rows {
			items = append(items, authRefusalEntryJSON{
				Reason:   row.Reason,
				Subject:  row.Subject,
				SourceIP: row.SourceIP,
				FirstAt:  row.FirstAt.UTC().Format(time.RFC3339Nano),
				LastAt:   row.LastAt.UTC().Format(time.RFC3339Nano),
				Count:    row.Count,
			})
		}
	}

	hasMore := int64(offset+len(items)) < total
	var nextCursor *string
	if hasMore {
		nextCursor = httpx.PtrOf(strconv.Itoa(offset + len(items)))
	}
	httpx.WriteJSON(w, http.StatusOK, adminRefusalsResponseJSON{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

type writeRefusalEntryJSON struct {
	ID        int64   `json:"id"`
	At        string  `json:"at"`
	SessionID *int64  `json:"session_id"`
	AgentID   *int64  `json:"agent_id"`
	ThreadID  *int64  `json:"thread_id"`
	Operation string  `json:"operation"`
	Status    int     `json:"status"`
	Code      string  `json:"code"`
	UserAgent *string `json:"user_agent"`
}

type adminWriteRefusalsResponseJSON struct {
	Items      []writeRefusalEntryJSON `json:"items"`
	Total      int64                   `json:"total"`
	HasMore    bool                    `json:"has_more"`
	NextCursor *string                 `json:"next_cursor"`
}

func (rt *Router) handleAdminWriteRefusals(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect write refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := httpx.QueryInt(r, "limit", 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	offset := 0
	if rawAfter := strings.TrimSpace(r.URL.Query().Get("after")); rawAfter != "" {
		if parsed, err := strconv.Atoi(rawAfter); err == nil && parsed > 0 {
			offset = parsed
		}
	}
	codeFilter, sinceTime, ok := rt.parseAdminWriteRefusalFilters(w, r)
	if !ok {
		return
	}

	items := make([]writeRefusalEntryJSON, 0)
	var total int64
	if rt.deps.Auth != nil {
		rows, count, err := rt.deps.Auth.ListWriteRefusals(r.Context(), ports.WriteRefusalFilter{Code: codeFilter, Since: sinceTime}, limit, offset)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		total = count
		for _, row := range rows {
			items = append(items, writeRefusalEntryJSON{
				ID:        row.ID,
				At:        row.At.UTC().Format(time.RFC3339Nano),
				SessionID: row.SessionID,
				AgentID:   row.AgentID,
				ThreadID:  row.ThreadID,
				Operation: row.Operation,
				Status:    row.Status,
				Code:      row.Code,
				UserAgent: row.UserAgent,
			})
		}
	}

	hasMore := int64(offset+len(items)) < total
	var nextCursor *string
	if hasMore {
		nextCursor = httpx.PtrOf(strconv.Itoa(offset + len(items)))
	}
	httpx.WriteJSON(w, http.StatusOK, adminWriteRefusalsResponseJSON{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

func (rt *Router) handleListAdminMachines(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	includeRetired := r.URL.Query().Get("retired") == "true" || r.URL.Query().Get("retired") == "1"
	// kind narrows the rows: "machine" leaves out the internal entries (the web
	// interface, the guest gateway), which no connector runs on.
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "machine" && kind != "application" {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Machine kind must be 'machine' or 'application'.",
			"Use kind=machine or kind=application, or leave it out.",
			apiv3.FieldProblem{Name: "kind", Problem: "must be machine or application"},
		))
		return
	}
	list, err := rt.deps.Machines.ListAdminMachines(r.Context(), actor, includeRetired)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	machineIDs := make([]int64, 0, len(list))
	for _, m := range list {
		machineIDs = append(machineIDs, m.ID)
	}

	activeTokens := make(map[int64]*adminMachineTokenJSON)
	mergedInto := make(map[int64]string)
	identitiesByMachine := make(map[int64][]adminMachineIdentityJSON)
	if rt.deps.Machines != nil && len(machineIDs) > 0 {
		details := rt.deps.Machines.GetAdminMachineDetails(r.Context(), machineIDs, rt.deps.Clock.Now().UTC().Add(-90*time.Second))
		for _, t := range details.Tokens {
			activeTokens[t.MachineID] = &adminMachineTokenJSON{
				IssuedAt:   t.IssuedAt.UTC().Format(time.RFC3339Nano),
				IssuedVia:  t.IssuedVia,
				LastUsedAt: httpx.NullableTimeStr(t.LastUsedAt),
				UsesCount:  t.UsesCount,
				LastIP:     t.LastIP,
			}
		}
		for id, name := range details.MergedInto {
			mergedInto[id] = name
		}
		for _, id := range details.Identities {
			identitiesByMachine[id.MachineID] = append(identitiesByMachine[id.MachineID], adminMachineIdentityJSON{
				Name:              id.Name,
				AgentType:         id.AgentType,
				Repo:              id.Repo,
				SessionsOpen:      id.SessionsOpen,
				SessionsListening: id.SessionsListening,
				LastSeenAt:        httpx.NullableTimeStr(id.LastSeenAt),
			})
		}
	}

	items := assembleAdminMachines(list, activeTokens, mergedInto, identitiesByMachine, kind, actor.UserID)
	httpx.WriteJSON(w, http.StatusOK, listAdminMachinesResponseJSON{
		Items:      items,
		Machines:   items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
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
func authenticate(authSvc *app.AuthService, logger *slog.Logger) func(http.Handler) http.Handler {
	var resolve func(context.Context, httpx.AuthCredentials) (domain.Actor, error)
	if authSvc != nil {
		resolve = func(ctx context.Context, c httpx.AuthCredentials) (domain.Actor, error) {
			return authSvc.ResolveActor(ctx, serviceCredentials(c))
		}
	}
	return httpx.AuthMiddleware(resolve, logger, isPublicOrigin, isReservedPath)
}

func serviceCredentials(c httpx.AuthCredentials) app.AuthCredentials {
	return app.NewAuthCredentials(string(c.MachineToken), c.SessionRef, string(c.InterfaceCookie),
		c.HasInterfaceHdr, string(c.GatewayToken), c.RemoteIP, c.UserAgent)
}

func isPublicOrigin(ip string) bool { return app.ClassifyOrigin(ip) == "public" }

func extractCredentials(r *http.Request) app.AuthCredentials {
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
