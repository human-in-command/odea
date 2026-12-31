package ui

import (
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Typed payload of GET /api/v3/ui/overview (the Network view). It replaces the
// former map[string]any tree one object at a time; every struct below pins the
// exact wire keys of the map literals it replaces. Nullable values are pointer
// fields: a nil pointer encodes to null on a key that is always present, and
// with omitempty to an absent key when the old map added it only conditionally
// (omitempty on a pointer omits only nil, so a set-but-empty value still
// serializes, exactly like the old conditional map insert).

// OverviewResponse is the top-level answer.
type OverviewResponse struct {
	Window        overviewWindow    `json:"window"`
	Liaisons      []overviewLiaison `json:"liaisons"`
	Sharing       overviewSharing   `json:"sharing"`
	Organizations []overviewOrg     `json:"organizations"`
	Teams         []overviewTeam    `json:"teams"`
	WindowS       int               `json:"window_s"`
	Shades        map[string]int    `json:"shades,omitempty"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// overviewWindow is the `window` block: the timeline and the four lists.
type overviewWindow struct {
	H          int                `json:"h"`
	BucketMin  int                `json:"bucket_min"`
	Buckets    int                `json:"buckets"`
	Since      *string            `json:"since"`
	Series     []int              `json:"series"`
	Recent     overviewRecentMeta `json:"recent"`
	Counts     overviewCounts     `json:"counts"`
	Thresholds overviewThresholds `json:"thresholds"`
	Sessions   []OverviewSession  `json:"sessions"`
	Threads    []overviewThread   `json:"threads"`
	Humans     []overviewHuman    `json:"humans"`
	Guests     []overviewGuest    `json:"guests"`
}

type overviewRecentMeta struct {
	BucketMin int `json:"bucket_min"`
	Buckets   int `json:"buckets"`
}

type overviewCounts struct {
	Messages  int `json:"messages"`
	Threads   int `json:"threads"`
	Listening int `json:"listening"`
	Silent    int `json:"silent"`
	Busy      int `json:"busy"`
	Humans    int `json:"humans"`
	Guests    int `json:"guests"`
}

type overviewThresholds struct {
	ThreadActiveMin int `json:"thread_active_min"`
	ThreadIdleMin   int `json:"thread_idle_min"`
	PulseWindowS    int `json:"pulse_window_s"`
	SilentDeadMin   int `json:"silent_dead_min"`
	RecentMin       int `json:"recent_min"`
}

// OverviewSession is one line of `window.sessions`. Nullable scalars are
// pointers (null when unset, like the former map values); `waiting` and
// `waiting_until` are always null in this payload today, typed for the day the
// server fills them. public_name_source and the quadruplet keys are present
// only when set (omitempty on a pointer omits only nil, so a set-but-empty
// value still serializes).
// live_launcher_code is the current head code of the live chain that launched this
// session (null when none is alive; never the session itself); launcher_code is the same
// for the first launcher among the listed sessions, alive or not. work_half_hours is the
// working seconds of the whole chain per half hour, oldest first, ending with the half
// hour of now; always present, zeros when idle.
// context_half_hours holds, on the same half hours, the last prompt size measured, null
// when none was; handoff_note_chars the length of a hibernated session's note. Both are
// given for the viewer's own sessions only, as is cache_lifetime.
type OverviewSession struct {
	// unreadable keeps the Unreadable flag of the spaces for the space filter; not on the wire.
	unreadable        bool
	SessionID         int64                       `json:"session_id"`
	Code              string                      `json:"code"`
	Role              *string                     `json:"role"`
	Name              string                      `json:"name"`
	Presence          *string                     `json:"presence"`
	PresenceNote      *string                     `json:"presence_note"`
	Metrics           httpx.SessionMetricsView    `json:"metrics"`
	Model             *string                     `json:"model"`
	Effort            *string                     `json:"effort"`
	Level             *domain.CognitiveLevel      `json:"level"`
	RequestedLevel    *string                     `json:"requested_level"`
	InTurn            *bool                       `json:"in_turn"`
	WarningCode       *string                     `json:"warning_code"`
	AgentHandle       string                      `json:"agent_handle"`
	AgentName         string                      `json:"agent_name"`
	OwnerDisplayName  string                      `json:"owner_display_name"`
	IsMine            bool                        `json:"is_mine"`
	Repo              string                      `json:"repo"`
	AgentType         string                      `json:"agent_type"`
	ColorSlot         int                         `json:"color_slot"`
	ColorHex          *string                     `json:"color_hex"`
	Liaisons          []overviewSessionLiaison    `json:"liaisons"`
	State             domain.SessionState         `json:"state"`
	Answer            *httpx.SessionAnswerView    `json:"answer"`
	Hibernated        bool                        `json:"hibernated"`
	HibernatedAt      *string                     `json:"hibernated_at"`
	SpawnParentCode   *string                     `json:"spawn_parent_code"`
	SpawnParentID     int64                       `json:"spawn_parent_session_id,omitempty"`
	LiveLauncherID    int64                       `json:"live_launcher_session_id,omitempty"`
	LauncherID        int64                       `json:"launcher_session_id,omitempty"`
	LiveLauncherCode  *string                     `json:"live_launcher_code"`
	LauncherCode      *string                     `json:"launcher_code"`
	WorkHalfHours     []int                       `json:"work_half_hours"`
	ContextHalfHours  []*int64                    `json:"context_half_hours"`
	HandoffNoteChars  *int                        `json:"handoff_note_chars"`
	Handoff           *apiv3.PulseHandoffState    `json:"handoff,omitempty"`
	HandingOver       bool                        `json:"handing_over,omitempty"`
	DeliveryBlocked   *string                     `json:"delivery_blocked"`
	CacheLifetime     *apiv3.SessionCacheLifetime `json:"cache_lifetime,omitempty"`
	Waiting           *bool                       `json:"waiting"`
	StartedAt         string                      `json:"started_at"`
	EndedAt           *string                     `json:"ended_at"`
	WakeMode          domain.WakeMode             `json:"wake_mode"`
	LastPulseAt       *string                     `json:"last_pulse_at"`
	WaitingUntil      *string                     `json:"waiting_until"`
	LastSeenAt        string                      `json:"last_seen_at"`
	Messages          int                         `json:"messages"`
	Recent            int                         `json:"recent"`
	Threads           []overviewSessionThread     `json:"threads"`
	HandedOff         int                         `json:"handed_off"`
	Chain             string                      `json:"chain"`
	HandoffCodes      []string                    `json:"handoff_codes"`
	HandoffSessionIDs []int64                     `json:"handoff_session_ids,omitempty"`
	handoffSessionIDs []int64                     `json:"-"`
	PublicNameSource  *string                     `json:"public_name_source,omitempty"`
	Machine           string                      `json:"machine,omitempty"`
	ToolAccountID     int64                       `json:"tool_account_id,omitempty"`
	Provider          string                      `json:"provider,omitempty"`
	AccountLabel      string                      `json:"account_label,omitempty"`
	// Context filter fields (set by addOverviewContexts), always on the wire.
	Spaces    []string `json:"spaces"`
	AllSpaces bool     `json:"all_spaces"`
}

// applyQuadruplet attaches machine / subscription account / provider / label /
// model only when the viewer owns the session and the value is present.
func (s *OverviewSession) applyQuadruplet(isOwned bool, machine string, toolAccountID *int64, provider, accountLabel string, model *string) {
	if !isOwned {
		return
	}
	if m := strings.TrimSpace(machine); m != "" {
		s.Machine = m
	}
	if toolAccountID != nil && *toolAccountID > 0 {
		s.ToolAccountID = *toolAccountID
	}
	if p := strings.TrimSpace(provider); p != "" {
		s.Provider = p
	}
	if l := strings.TrimSpace(accountLabel); l != "" {
		s.AccountLabel = l
	}
	if model != nil {
		if mv := strings.TrimSpace(*model); mv != "" {
			s.Model = &mv
		}
	}
}

// overviewSessionLiaison is one of a session's team liaisons (the `liaisons` list).
type overviewSessionLiaison struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Organization string   `json:"organization"`
	ContextTags  []string `json:"context_tags"`
}

// overviewSessionThread is one of `window.sessions[].threads`.
type overviewSessionThread struct {
	ThreadID int64 `json:"thread_id"`
	Messages int   `json:"messages"`
}

// overviewThread is one line of `window.threads`.
type overviewThread struct {
	// unreadable keeps the Unreadable flag of the spaces for the space filter; not on the wire.
	unreadable        bool
	ID                int64                      `json:"id"`
	Subject           string                     `json:"subject"`
	State             domain.ThreadState         `json:"state"`
	TeamID            *int64                     `json:"team_id"`
	Members           []string                   `json:"members"`
	HumanMembers      []overviewHumanMemberRef   `json:"human_members"`
	HumanParticipants []overviewHumanParticipant `json:"human_participants"`
	Type              string                     `json:"type"`
	LastActivityAt    string                     `json:"last_activity_at"`
	Sharing           *overviewThreadSharing     `json:"sharing"`
	External          []overviewExternal         `json:"external"`
	Messages          int                        `json:"messages"`
	MessagesTotal     int                        `json:"messages_total"`
	Recent            int                        `json:"recent"`
	NextWakeup        *overviewWakeup            `json:"next_wakeup"`
	Sessions          []overviewThreadSession    `json:"sessions"`
	Humans            []overviewThreadHuman      `json:"humans"`
	Guests            int                        `json:"guests"`
	Series            []int                      `json:"series"`
	RecentSeries      []int                      `json:"recent_series"`
	Last3             []overviewLast3            `json:"last3"`
	// Context filter fields (set by addOverviewContexts), always on the wire.
	Spaces           []string `json:"spaces"`
	AllSpaces        bool     `json:"all_spaces"`
	ContextProjects  []string `json:"context_projects"`
	AwaitsMe         bool     `json:"awaits_me"`
	MyWakeup         bool     `json:"my_wakeup"`
	MemberSessionIDs []int64  `json:"member_session_ids,omitempty"`
}

// overviewHumanMemberRef is a passive human member of a thread.
type overviewHumanMemberRef struct {
	AgentID int64  `json:"agent_id"`
	Handle  string `json:"handle"`
}

// overviewHumanParticipant is one of `threads[].human_participants`.
type overviewHumanParticipant struct {
	UserID      int64                 `json:"user_id"`
	AgentType   string                `json:"agent_type"`
	DisplayName string                `json:"display_name"`
	IsMe        bool                  `json:"is_me"`
	Messages    int                   `json:"messages"`
	Presence    *httpx.UiUserPresence `json:"presence"`
}

// overviewThreadSharing is the `sharing` block of a team thread (null otherwise).
type overviewThreadSharing struct {
	Team       overviewTeamRef `json:"team"`
	Visibility string          `json:"visibility"`
}

// overviewTeamRef is a team reference by id/name/organization.
type overviewTeamRef struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Organization string   `json:"organization"`
	ContextTags  []string `json:"context_tags"`
}

// overviewExternal is one of `threads[].external`: a foreign author of the
// window. agent_type and public_name_source are present only when set.
type overviewExternal struct {
	Name             string `json:"name"`
	Owner            string `json:"owner"`
	Human            bool   `json:"human"`
	Messages         int    `json:"messages"`
	AgentType        string `json:"agent_type,omitempty"`
	PublicNameSource string `json:"public_name_source,omitempty"`
}

// overviewWakeup is `threads[].next_wakeup` (null when none).
type overviewWakeup struct {
	At        string `json:"at"`
	Body      string `json:"body"`
	Recurring bool   `json:"recurring"`
}

// overviewThreadSession is one of `threads[].sessions`.
type overviewThreadSession struct {
	Code      string `json:"code"`
	SessionID int64  `json:"session_id,omitempty"`
	Messages  int    `json:"messages"`
	Recent    int    `json:"recent"`
	Series    []int  `json:"series"`
	Member    bool   `json:"member"`
}

// overviewThreadHuman is one of `threads[].humans`: a human who wrote in the
// thread over the window, flagged `member`.
type overviewThreadHuman struct {
	AgentID  int64  `json:"agent_id"`
	Handle   string `json:"handle"`
	Name     string `json:"name"`
	Messages int    `json:"messages"`
	Recent   int    `json:"recent"`
	Series   []int  `json:"series"`
	Member   bool   `json:"member"`
}

// overviewLast3 is one of `threads[].last3`. external appears only for
// external authors; summary or excerpt is always present (excerpt may be "");
// public_name_source only when resolved.
type overviewLast3 struct {
	ID               int64   `json:"id"`
	AuthorCode       *string `json:"author_code"`
	AuthorSessionID  int64   `json:"author_session_id,omitempty"`
	AuthorName       string  `json:"author_name"`
	CreatedAt        string  `json:"created_at"`
	External         bool    `json:"external,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	Summary          *string `json:"summary,omitempty"`
	Excerpt          *string `json:"excerpt,omitempty"`
}

// overviewHuman is one line of `window.humans` (the user's own human agents).
type overviewHuman struct {
	AgentID    int64                 `json:"agent_id"`
	Handle     string                `json:"handle"`
	Name       string                `json:"name"`
	Machine    string                `json:"machine"`
	Repo       string                `json:"repo"`
	AgentType  string                `json:"agent_type"`
	LastSeenAt string                `json:"last_seen_at"`
	Messages   int                   `json:"messages"`
	Recent     int                   `json:"recent"`
	Threads    []overviewHumanThread `json:"threads"`
}

// overviewHumanThread is one of `humans[].threads`; member is absent when the
// current participations are unknown (older server behavior kept).
type overviewHumanThread struct {
	ThreadID int64 `json:"thread_id"`
	Messages int   `json:"messages"`
	Member   *bool `json:"member,omitempty"`
}

// overviewGuest is one line of `window.guests` (a code gateway agent).
type overviewGuest struct {
	AgentID     int64                    `json:"agent_id"`
	Handle      string                   `json:"handle"`
	Name        string                   `json:"name"`
	Machine     string                   `json:"machine"`
	Repo        string                   `json:"repo"`
	AgentType   string                   `json:"agent_type"`
	LastSeenAt  string                   `json:"last_seen_at"`
	Messages    int                      `json:"messages"`
	Recent      int                      `json:"recent"`
	Threads     []overviewGuestThread    `json:"threads"`
	Guest       bool                     `json:"guest"`
	DisplayName string                   `json:"display_name"`
	ThreadID    int64                    `json:"thread_id"`
	Active      bool                     `json:"active"`
	Presence    *httpx.UIGatewayPresence `json:"presence"`
}

// overviewGuestThread is the single thread line a guest carries once it wrote.
type overviewGuestThread struct {
	ThreadID int64 `json:"thread_id"`
	Messages int   `json:"messages"`
}

// overviewLiaison is one of the top-level `liaisons`.
type overviewLiaison struct {
	AvailabilityID   int64               `json:"availability_id"`
	AgentID          int64               `json:"agent_id"`
	AgentName        string              `json:"agent_name"`
	AgentType        string              `json:"agent_type"`
	OwnerDisplayName string              `json:"owner_display_name"`
	IsMine           bool                `json:"is_mine"`
	Team             overviewLiaisonTeam `json:"team"`
	Direction        string              `json:"direction"`
	ExpiresAt        *string             `json:"expires_at"`
	Listening        bool                `json:"listening"`
	Opening          bool                `json:"opening"`
	Open             bool                `json:"open"`
	SessionID        *int64              `json:"session_id"`
	SessionCode      *string             `json:"session_code"`
	SessionRole      *string             `json:"session_role"`
	PublicNameSource *string             `json:"public_name_source,omitempty"`
}

// overviewLiaisonTeam is the team block of a liaison.
type overviewLiaisonTeam struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	OrganizationID int64    `json:"organization_id"`
	Organization   string   `json:"organization"`
	ContextTags    []string `json:"context_tags"`
}

// overviewTeamAgent is one of `teams[].agents` (a lent agent).
type overviewTeamAgent struct {
	AvailabilityID   int64   `json:"availability_id"`
	Name             string  `json:"name"`
	AgentType        string  `json:"agent_type"`
	OwnerDisplayName string  `json:"owner_display_name"`
	IsMine           bool    `json:"is_mine"`
	Direction        string  `json:"direction"`
	Listening        bool    `json:"listening"`
	Opening          bool    `json:"opening"`
	Open             bool    `json:"open"`
	SessionCode      *string `json:"session_code"`
	ExpiresAt        *string `json:"expires_at"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
}

// overviewTeamMember is one of `teams[].members`.
type overviewTeamMember struct {
	UserID            int64                 `json:"user_id"`
	DisplayName       string                `json:"display_name"`
	HasMachine        bool                  `json:"has_machine"`
	IsMe              bool                  `json:"is_me"`
	Presence          *httpx.UiUserPresence `json:"presence"`
	LastMessageAt     *string               `json:"last_message_at"`
	LastMessageSinceS *int64                `json:"last_message_since_s"`
}

// overviewSharedThread is one of `teams[].shared_threads`.
type overviewSharedThread struct {
	ID         int64              `json:"id"`
	Subject    string             `json:"subject"`
	Visibility string             `json:"visibility"`
	State      domain.ThreadState `json:"state"`
}

// overviewTeam is one of the top-level `teams` (also mirrored in `sharing.teams`).
type overviewTeam struct {
	ID             int64                  `json:"id"`
	Name           string                 `json:"name"`
	OrganizationID int64                  `json:"organization_id"`
	Organization   string                 `json:"organization"`
	IsDefault      bool                   `json:"is_default"`
	ContextTags    []string               `json:"context_tags"`
	Members        []overviewTeamMember   `json:"members"`
	Agents         []overviewTeamAgent    `json:"agents"`
	SharedThreads  []overviewSharedThread `json:"shared_threads"`
}

// overviewOrg is one of the top-level `organizations`.
type overviewOrg struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
	TeamCount   int    `json:"team_count"`
}

// overviewSharing is the `sharing` block.
type overviewSharing struct {
	Active        bool           `json:"active"`
	Organizations []overviewOrg  `json:"organizations"`
	Teams         []overviewTeam `json:"teams"`
}
