package ui

import "odea/server/internal/domain"

// Typed JSON contracts of the home-screen endpoints (logout, me, for-you, overview,
// network, activity). Structs mirror the exact keys and nullability of the previous
// untyped literals: pointers without omitempty render null when unset, and slices
// built with make(..., 0) render [] when empty.

// logoutResponse is the answer of POST /api/v3/ui/logout.
type logoutResponse struct {
	Ok bool `json:"ok"`
}

// meOrg is one organization of GET /api/v3/ui/me.
type meOrg struct {
	ID    int64                  `json:"id"`
	Name  string                 `json:"name"`
	Role  string                 `json:"role"`
	State domain.OrgAccountState `json:"state"`
}

// meUser is the "user" block of GET /api/v3/ui/me.
type meUser struct {
	ID            int64                  `json:"id"`
	Login         string                 `json:"login"`
	DisplayName   string                 `json:"display_name"`
	Email         string                 `json:"email"`
	PlatformAdmin bool                   `json:"platform_admin"`
	Kind          domain.AccountKind     `json:"kind"`
	State         domain.OrgAccountState `json:"state"`
	CreatedAt     string                 `json:"created_at"`
}

// mePreferences is the "preferences" block; the two fallback fields are
// pointers without omitempty: null when unset, never absent.
type mePreferences struct {
	Display                       string `json:"display"`
	AutoSuccessor                 bool   `json:"auto_successor"`
	AutoSuccessorThreshold        int    `json:"auto_successor_threshold"`
	AutoSwitchOnUnavailable       bool   `json:"auto_switch_on_unavailable"`
	WakeupsPaused                 bool   `json:"wakeups_paused"`
	WarmHibernateEnabled          bool   `json:"warm_hibernate_enabled"`
	WarmHibernateIdleMinutes      int    `json:"warm_hibernate_idle_minutes"`
	WarmHibernateContextMin       int    `json:"warm_hibernate_context_min"`
	WarmHibernateFallbackRequests *int   `json:"warm_hibernate_fallback_requests"`
	WarmHibernateFallbackTokens   *int64 `json:"warm_hibernate_fallback_tokens"`
}

// meResponse is the top-level GET /api/v3/ui/me payload; Organization is a
// pointer to orgs[0], null when the user has no organization.
type meResponse struct {
	User          meUser        `json:"user"`
	Organization  *meOrg        `json:"organization"`
	Organizations []meOrg       `json:"organizations"`
	PlatformAdmin bool          `json:"platform_admin"`
	Preferences   mePreferences `json:"preferences"`
}

// Network graph DTOs of GET /api/v3/ui/network.
type NetworkMachine struct {
	ID             int64              `json:"id"`
	Name           string             `json:"name"`
	Kind           domain.MachineKind `json:"kind"`
	Online         bool               `json:"online"`
	ActiveSessions int                `json:"active_sessions"`
}

type networkSession struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Handle      string `json:"handle"`
	AgentName   string `json:"agent_name"`
	AgentType   string `json:"agent_type"`
	MachineID   int64  `json:"machine_id"`
	MachineName string `json:"machine_name"`
	Repo        string `json:"repo"`
	Role        string `json:"role"`
	LastSeenAt  string `json:"last_seen_at"`
}

type networkThread struct {
	ID             int64              `json:"id"`
	Subject        string             `json:"subject"`
	State          domain.ThreadState `json:"state"`
	MessageCount   int                `json:"message_count"`
	LastActivityAt string             `json:"last_activity_at"`
}

type networkLink struct {
	SourceType string                 `json:"source_type"`
	SourceID   int64                  `json:"source_id"`
	TargetType string                 `json:"target_type"`
	TargetID   int64                  `json:"target_id"`
	Kind       domain.NetworkLinkKind `json:"kind"`
	Weight     int                    `json:"weight"`
}

// networkResponse is the top-level GET /api/v3/ui/network payload.
type networkResponse struct {
	Machines   []NetworkMachine `json:"machines"`
	Sessions   []networkSession `json:"sessions"`
	Threads    []networkThread  `json:"threads"`
	Links      []networkLink    `json:"links"`
	WindowH    int              `json:"window_h"`
	ServerTime string           `json:"server_time"`
}

// activityEntry is one entry of GET /api/v3/ui/activity; Details stays any
// (json.Unmarshal of a dynamic JSONB column: null when empty).
type activityEntry struct {
	ID             int64                 `json:"id"`
	At             string                `json:"at"`
	ActorKind      domain.AuditActorKind `json:"actor_kind"`
	ActorUserID    *int64                `json:"actor_user_id"`
	ActorAgentID   *int64                `json:"actor_agent_id"`
	ActorSessionID *int64                `json:"actor_session_id"`
	Action         string                `json:"action"`
	ObjectType     string                `json:"object_type"`
	ObjectID       *int64                `json:"object_id"`
	Details        any                   `json:"details"`
}

// activityListResponse is the top-level GET /api/v3/ui/activity payload;
// Items repeats Entries exactly as the former map did.
type activityListResponse struct {
	Entries    []activityEntry `json:"entries"`
	Items      []activityEntry `json:"items"`
	Count      int             `json:"count"`
	ServerTime string          `json:"server_time"`
}
