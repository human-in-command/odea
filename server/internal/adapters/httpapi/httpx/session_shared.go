package httpx

import (
	"sort"

	"odea/shared/apiv3"
)

// WorkingThreadStateJSON is the per-thread working indicator serialized in activity responses.
type WorkingThreadStateJSON struct {
	HasWorkingAgent     bool     `json:"has_working_agent"`
	Direct              bool     `json:"direct"`
	Via                 *string  `json:"via"`
	WorkingAgents       []string `json:"working_agents"`
	HasBackgroundJob    bool     `json:"has_background_job"`
	BackgroundJobAgents []string `json:"background_job_agents"`
}

// AutoHandoffSettingsResponse is the payload of GET/PUT /api/v3/ui/settings/auto-handoff.
// Every key is always present, exactly as the former map[string]any did; the two
// warm_hibernate_fallback_* fields are pointers without omitempty, so an unset value
// still renders as null (never absent).
type AutoHandoffSettingsResponse struct {
	Active                        bool     `json:"active"`
	Threshold                     int      `json:"threshold"`
	OnUnavailable                 bool     `json:"on_unavailable"`
	WakeupsPaused                 bool     `json:"wakeups_paused"`
	WarmHibernateEnabled          bool     `json:"warm_hibernate_enabled"`
	WarmHibernateIdleMinutes      int      `json:"warm_hibernate_idle_minutes"`
	WarmHibernateContextMin       int      `json:"warm_hibernate_context_min"`
	WarmHibernateFallbackRequests *int     `json:"warm_hibernate_fallback_requests"`
	WarmHibernateFallbackTokens   *int64   `json:"warm_hibernate_fallback_tokens"`
	Default                       int      `json:"default"`
	Min                           int      `json:"min"`
	Max                           int      `json:"max"`
	Proposed                      []int    `json:"proposed"`
	Tools                         []string `json:"tools"`
	Today                         int64    `json:"today"`
	// Unread names the parts that could not be read.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// SessionCapabilitiesSummaryJSON is the capability summary of a participant:
// the declared keys, and the reason of each absent one. Both are always
// present, never null.
type SessionCapabilitiesSummaryJSON struct {
	No  map[string]string `json:"no"`
	Yes []string          `json:"yes"`
}

// ParseSessionCapabilitiesSummary builds a participant's capability summary
// from its raw capabilities JSON and active deliverer status.
func ParseSessionCapabilitiesSummary(raw []byte, hasActiveDeliverer bool) SessionCapabilitiesSummaryJSON {
	present, missing := ParseSessionCapabilitiesRaw(raw)
	yes := make([]string, 0, len(present))
	for k := range present {
		yes = append(yes, k)
	}
	sort.Strings(yes)
	no := make(map[string]string, len(DefaultSessionCapabilityKeys))
	for k, v := range missing {
		no[k] = v
	}
	defaultReason := "not declared: no active connector"
	if hasActiveDeliverer {
		defaultReason = "not declared"
	}
	for _, k := range DefaultSessionCapabilityKeys {
		if _, ok := present[k]; ok {
			continue
		}
		if _, ok := no[k]; !ok {
			no[k] = defaultReason
		}
	}
	return SessionCapabilitiesSummaryJSON{No: no, Yes: yes}
}
