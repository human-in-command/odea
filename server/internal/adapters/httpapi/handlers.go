package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/app"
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
	Metrics     *Metrics
	ReadyCheck  func(ctx context.Context) error
	ShutdownCtx context.Context

	DB               *pgxpool.Pool
	Auth             *app.AuthService
	Enrollment       *app.EnrollmentService
	Machines         *app.MachineService
	Sessions         *app.SessionService
	Messaging        *app.MessagingService
	Content          *app.ContentService
	Orchestration    *app.OrchestrationService
	Projects         *app.ProjectsService
	UI               *app.UIService
	Incidents        *app.IncidentService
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
	if rt.deps.DB == nil {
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

	tx, err := rt.deps.DB.Begin(ctx)
	if err != nil {
		rt.healthWriteOK = false
		rt.healthWriteAt = now
		rt.healthWriteErr = err.Error()
		return false, now, err.Error()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_refusals (reason, subject, source_ip, first_at, last_at)
		VALUES ('probe', 'odea-selftest', '-', $1, $1)
		ON CONFLICT (reason, subject, source_ip) DO UPDATE SET last_at = EXCLUDED.last_at
	`, now); err != nil {
		rt.healthWriteOK = false
		rt.healthWriteAt = now
		rt.healthWriteErr = err.Error()
		return false, now, err.Error()
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM auth_refusals WHERE reason = 'probe' AND subject = 'odea-selftest' AND source_ip = '-'
	`); err != nil {
		rt.healthWriteOK = false
		rt.healthWriteAt = now
		rt.healthWriteErr = err.Error()
		return false, now, err.Error()
	}
	if err := tx.Commit(ctx); err != nil {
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
	actor, ok := ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := queryInt(r, "limit", 50)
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
			WriteError(w, r, rt.deps.Logger, err)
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
		nextCursor = ptrOf(strconv.Itoa(offset + len(items)))
	}
	WriteJSON(w, http.StatusOK, adminRefusalsResponseJSON{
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
	actor, ok := ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Platform administrator privileges are required to inspect write refusals.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	limit := queryInt(r, "limit", 50)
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
			WriteError(w, r, rt.deps.Logger, err)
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
		nextCursor = ptrOf(strconv.Itoa(offset + len(items)))
	}
	WriteJSON(w, http.StatusOK, adminWriteRefusalsResponseJSON{
		Items:      items,
		Total:      total,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

func (rt *Router) handleListAdminMachines(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	includeRetired := r.URL.Query().Get("retired") == "true" || r.URL.Query().Get("retired") == "1"
	// kind narrows the rows: "machine" leaves out the internal entries (the web
	// interface, the guest gateway), which no connector runs on.
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != "machine" && kind != "application" {
		WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Machine kind must be 'machine' or 'application'.",
			"Use kind=machine or kind=application, or leave it out.",
			apiv3.FieldProblem{Name: "kind", Problem: "must be machine or application"},
		))
		return
	}
	list, err := rt.deps.Machines.ListAdminMachines(r.Context(), actor, includeRetired)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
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
				LastUsedAt: nullableTimeStr(t.LastUsedAt),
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
				LastSeenAt:        nullableTimeStr(id.LastSeenAt),
			})
		}
	}

	items := assembleAdminMachines(list, activeTokens, mergedInto, identitiesByMachine, kind, actor.UserID)
	WriteJSON(w, http.StatusOK, listAdminMachinesResponseJSON{
		Items:      items,
		Machines:   items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}

func (rt *Router) handleListConnectorSessions(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	list, err := rt.deps.Sessions.ListConnectorSessions(r.Context(), actor)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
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
				items[i].Deliverer = optPtr(cm.deliverer)
				items[i].MeasuredAt = optPtr(nullableTimeStr(cm.measuredAt))
			} else {
				items[i].Deliverer = optNull[string]()
				items[i].MeasuredAt = optNull[string]()
			}
		}
	}
	WriteJSON(w, http.StatusOK, apiv3.ConnectorSessionsResponse{
		Machine:  actor.MachineName,
		Sessions: items,
	})
}
