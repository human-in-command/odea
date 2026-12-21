package httpapi

import (
	"encoding/json"
	"sort"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// sessionCapabilitiesSummaryJSON is the capability summary of a participant:
// the declared keys, and the reason of each absent one. Both are always
// present, never null.
type sessionCapabilitiesSummaryJSON struct {
	No  map[string]string `json:"no"`
	Yes []string          `json:"yes"`
}

// capabilityDeclarationJSON is the connector declaration metadata on a session.
// contract, declared_at, tool and version are null when unset.
type capabilityDeclarationJSON struct {
	Contract   json.RawMessage `json:"contract"`
	DeclaredAt *string         `json:"declared_at"`
	Tool       *string         `json:"tool"`
	Version    *string         `json:"version"`
}

// sessionWakeupSummaryJSON is the push wakeup status of a session. All fields
// are always present.
type sessionWakeupSummaryJSON struct {
	Mode   domain.WakeMode     `json:"mode"`
	Reason string              `json:"reason"`
	Source domain.WakeupSource `json:"source"`
	Yes    bool                `json:"yes"`
}

// sessionUsageSummaryJSON is the token usage summary of a session. at is null
// when no token measurement timestamp was recorded; cache_write and requests
// are null when unreported.
type sessionUsageSummaryJSON struct {
	At                *string            `json:"at"`
	CacheRead         int64              `json:"cache_read"`
	CacheWrite        *int64             `json:"cache_write"`
	CacheWriteMeasure apiv3.MeasureState `json:"cache_write_measure"`
	Input             int64              `json:"input"`
	Output            int64              `json:"output"`
	Requests          *int               `json:"requests"`
	RequestsMeasure   apiv3.MeasureState `json:"requests_measure"`
}

// sessionEffortSummaryJSON is the measured reasoning effort of a session.
// Level is the reasoning effort slug the tool/connector declared (for example
// "low", "xhigh", "refused-level"): the connector owns this free text, it is
// not a closed server list, so it stays a plain string.
type sessionEffortSummaryJSON struct {
	// exception: connector-owned reasoning-effort slug (free text), not a closed server list.
	Level  string `json:"level"`
	Source string `json:"source"`
}

// sessionQuotaWindowJSON is one quota window measurement for a session's
// attached tool account. resets_at and utilization are null when unset.
type sessionQuotaWindowJSON struct {
	MeasuredAt  string           `json:"measured_at"`
	ResetsAt    *string          `json:"resets_at"`
	Scope       string           `json:"scope"`
	Unit        domain.QuotaUnit `json:"unit"`
	Utilization *float64         `json:"utilization"`
	Window      string           `json:"window"`
}

// sessionQuotaSummaryJSON is the quota summary of a session's tool account.
// windows is always [] (never null).
type sessionQuotaSummaryJSON struct {
	Provider    string                   `json:"provider"`
	ToolAccount string                   `json:"tool_account"`
	Windows     []sessionQuotaWindowJSON `json:"windows"`
}

// sessionLaunchedThreadJSON is the thread linked to a launched session action.
type sessionLaunchedThreadJSON struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// sessionLaunchedItemJSON is one spawn/launch action initiated by a session.
// code, role, session_id and thread are null when unset.
type sessionLaunchedItemJSON struct {
	ActionID     int64                      `json:"action_id"`
	Code         *string                    `json:"code"`
	Declared     bool                       `json:"declared"`
	LastActivity string                     `json:"last_activity"`
	Role         *string                    `json:"role"`
	SessionID    *int64                     `json:"session_id"`
	Since        string                     `json:"since"`
	Thread       *sessionLaunchedThreadJSON `json:"thread"`
}

// sessionCapabilitiesResponse is GET /api/v3/sessions/{session_id}/capabilities.
// declaration, effort, quota, source, usage and waiting are null when unset;
// launched is always [] (never null).
type sessionCapabilitiesResponse struct {
	AgentType         string                         `json:"agent_type"`
	Capabilities      map[string]capabilityEntryJSON `json:"capabilities"`
	Code              string                         `json:"code"`
	Declaration       *capabilityDeclarationJSON     `json:"declaration"`
	Effort            *sessionEffortSummaryJSON      `json:"effort"`
	Handle            string                         `json:"handle"`
	Launched          []sessionLaunchedItemJSON      `json:"launched"`
	Metrics           httpx.SessionMetricsView       `json:"metrics"`
	Quota             *sessionQuotaSummaryJSON       `json:"quota"`
	SessionID         int64                          `json:"session_id"`
	Source            *domain.CapabilitiesSource     `json:"source"`
	Usage             *sessionUsageSummaryJSON       `json:"usage"`
	VocabularyVersion int                            `json:"vocabulary_version"`
	Waiting           *string                        `json:"waiting"`
	WakeMode          domain.WakeMode                `json:"wake_mode"`
	Wakeup            sessionWakeupSummaryJSON       `json:"wakeup"`
}

// defaultSessionCapabilities is the capability table of a session before any
// declaration: every known capability absent, at its own level.
func defaultSessionCapabilities() map[string]capabilityEntryJSON {
	out := make(map[string]capabilityEntryJSON, len(httpx.DefaultSessionCapabilityKeys))
	for _, k := range httpx.DefaultSessionCapabilityKeys {
		out[k] = codedAbsentCapabilityEntry(apiv3.CapabilityUnavailable, capabilityLevel(k), domain.NoticeNoActiveConnector)
	}
	return out
}

func parseSessionCapabilitiesSummary(raw []byte, hasActiveDeliverer bool) sessionCapabilitiesSummaryJSON {
	present, missing := httpx.ParseSessionCapabilitiesRaw(raw)
	yes := make([]string, 0, len(present))
	for k := range present {
		yes = append(yes, k)
	}
	sort.Strings(yes)
	no := make(map[string]string, len(httpx.DefaultSessionCapabilityKeys))
	for k, v := range missing {
		no[k] = v
	}
	defaultReason := "not declared: no active connector"
	if hasActiveDeliverer {
		defaultReason = "not declared"
	}
	for _, k := range httpx.DefaultSessionCapabilityKeys {
		if _, ok := present[k]; ok {
			continue
		}
		if _, ok := no[k]; !ok {
			no[k] = defaultReason
		}
	}
	return sessionCapabilitiesSummaryJSON{No: no, Yes: yes}
}
