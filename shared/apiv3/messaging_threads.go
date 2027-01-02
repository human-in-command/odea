package apiv3

// Participant is a participant of a thread on the wire.
type Participant struct {
	ID               int64           `json:"id"`
	AgentID          int64           `json:"agent_id"`
	SessionID        *int64          `json:"session_id"`
	Handle           *string         `json:"handle"`
	Ref              *string         `json:"ref"`
	SessionCode      *string         `json:"session_code"`
	SessionRole      *string         `json:"session_role"`
	Name             string          `json:"name"`
	Machine          *string         `json:"machine"`
	AgentType        string          `json:"agent_type"`
	Role             ParticipantRole `json:"role"`
	JoinedAt         string          `json:"joined_at"`
	ReadsFrom        int64           `json:"reads_from"`
	DisplayName      *string         `json:"display_name,omitempty"`
	PublicNameSource *string         `json:"public_name_source,omitempty"`
	OwnerDisplayName *string         `json:"owner_display_name,omitempty"`
	External         *bool           `json:"external,omitempty"`
}

// ThreadGoalResultResponse is a thread goal after a set or confirm call (sorted JSON names, as the former map encoder used).
type ThreadGoalResultResponse struct {
	Confirmed       bool        `json:"confirmed"`
	Goal            string      `json:"goal"`
	GoalDate        string      `json:"goal_date"`
	GoalReviewedAt  string      `json:"goal_reviewed_at"`
	GoalReviewedBy  *string     `json:"goal_reviewed_by"`
	GoalStale       bool        `json:"goal_stale"`
	Hint            string      `json:"hint,omitempty"`
	ID              int64       `json:"id"`
	State           ThreadState `json:"state"`
	Subject         string      `json:"subject"`
	SystemMessageID int64       `json:"system_message_id"`
}

// Thread is a thread object returned by create, close, reopen, and invite responses.
type Thread struct {
	ID                int64               `json:"id"`
	Type              ThreadType          `json:"type"`
	Subject           string              `json:"subject"`
	Goal              *string             `json:"goal"`
	GoalStale         bool                `json:"goal_stale"`
	GoalDate          *string             `json:"goal_date"`
	GoalReviewedAt    *string             `json:"goal_reviewed_at"`
	GoalReviewedBy    *string             `json:"goal_reviewed_by"`
	GoalMessagesSince int                 `json:"goal_messages_since"`
	State             ThreadState         `json:"state"`
	Scope             string              `json:"scope"`
	Access            ThreadAccess        `json:"access"`
	TeamVisibility    string              `json:"team_visibility"`
	CreatedBy         string              `json:"created_by"`
	CreatedAt         string              `json:"created_at"`
	LastMessageID     *int64              `json:"last_message_id"`
	LastActivityAt    string              `json:"last_activity_at"`
	ClosedAt          *string             `json:"closed_at"`
	ClosedBy          *string             `json:"closed_by"`
	ClosedReason      *ThreadClosedReason `json:"closed_reason"`
	Conclusion        *string             `json:"conclusion"`
	ReopenedAt        *string             `json:"reopened_at"`
	ArchivedAt        *string             `json:"archived_at"`
	RefersTo          *int64              `json:"refers_to"`
	Participants      []Participant       `json:"participants"`
	Hint              *string             `json:"hint,omitempty"`
	Reminders         []ConductReminder   `json:"reminders,omitempty"`
	SessionRedirects  []SessionRedirect   `json:"session_redirects,omitempty"`
}

// ThreadTeam is the team of a team-scoped thread (only id and an empty tag list are known when the team could not be loaded).
type ThreadTeam struct {
	ContextTags  []string `json:"context_tags"`
	ID           int64    `json:"id"`
	Name         *string  `json:"name"`
	OrgID        *int64   `json:"org_id"`
	OrgName      *string  `json:"org_name"`
	Organization *string  `json:"organization"`
}

// JoinThreadResponse is returned by POST /api/v3/threads/{thread_id}/join.
type JoinThreadResponse struct {
	OK          bool        `json:"ok"`
	ThreadID    int64       `json:"thread_id"`
	Added       bool        `json:"added"`
	Participant Participant `json:"participant"`
}

// LeaveThreadResponse is returned by POST /api/v3/threads/{thread_id}/leave.
type LeaveThreadResponse struct {
	ThreadID        int64   `json:"thread_id"`
	Removed         string  `json:"removed"`
	Reason          *string `json:"reason"`
	SystemMessageID int64   `json:"system_message_id"`
	ClosedRequests  []int64 `json:"closed_requests,omitempty"`
}

// RemoveParticipantResponse is returned by POST /api/v3/threads/{thread_id}/participants/removal.
type RemoveParticipantResponse struct {
	ThreadID        int64  `json:"thread_id"`
	Removed         string `json:"removed"`
	SystemMessageID int64  `json:"system_message_id"`
}

// ThreadMandate is the mandate summary on a thread list item; holder is always null.
type ThreadMandate struct {
	Holder *string           `json:"holder"`
	Mode   ThreadMandateMode `json:"mode"`
}

// ThreadMark is the pin or mark the viewer set on a thread.
type ThreadMark struct {
	Kind  ThreadMarkKind `json:"kind"`
	Note  *string        `json:"note"`
	Since string         `json:"since"`
}

// ThreadNextWakeup is the next active wakeup of a thread.
type ThreadNextWakeup struct {
	At        string `json:"at"`
	Body      string `json:"body"`
	Recurring bool   `json:"recurring"`
}

// ThreadListParticipant is one participant of a thread in the list.
type ThreadListParticipant struct {
	AccountLabel     string  `json:"account_label,omitempty"`
	AgentType        string  `json:"agent_type"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         bool    `json:"external,omitempty"`
	Handle           *string `json:"handle"`
	Machine          *string `json:"machine"`
	Messages         int     `json:"messages"`
	Model            string  `json:"model,omitempty"`
	Name             string  `json:"name"`
	OwnerDisplayName string  `json:"owner_display_name,omitempty"`
	Presence         *string `json:"presence"`
	PresenceAt       *string `json:"presence_at"`
	PresenceNote     *string `json:"presence_note"`
	Provider         string  `json:"provider,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	Ref              string  `json:"ref,omitempty"`
	Repo             *string `json:"repo"`
	Role             string  `json:"role"`
	SessionCode      *string `json:"session_code"`
	SessionID        *int64  `json:"session_id"`
	SessionRole      *string `json:"session_role"`
	ToolAccountID    *int64  `json:"tool_account_id,omitempty"`
}

// ThreadListItem is one thread of the thread list on the wire.
type ThreadListItem struct {
	Access               ThreadAccess            `json:"access"`
	AllSpaces            bool                    `json:"all_spaces"`
	AwaitsMe             bool                    `json:"awaits_me"`
	BackgroundJobAgents  []string                `json:"background_job_agents"`
	ContextProjects      []string                `json:"context_projects"`
	CreatedAt            string                  `json:"created_at"`
	CreatedBy            *AgentIdentity          `json:"created_by"`
	Dimmed               bool                    `json:"dimmed"`
	Entry                ThreadEntry             `json:"entry"`
	Goal                 *string                 `json:"goal"`
	GoalDate             *string                 `json:"goal_date"`
	GoalMessagesSince    int                     `json:"goal_messages_since"`
	GoalReviewedAt       *string                 `json:"goal_reviewed_at"`
	GoalReviewedBy       *string                 `json:"goal_reviewed_by"`
	GoalStale            bool                    `json:"goal_stale"`
	HasBackgroundJob     bool                    `json:"has_background_job"`
	HasWorkingAgent      bool                    `json:"has_working_agent"`
	ID                   int64                   `json:"id"`
	LastActivityAt       string                  `json:"last_activity_at"`
	LastDeparture        *string                 `json:"last_departure"`
	LastMessageAuthor    *string                 `json:"last_message_author"`
	LastMessageID        *int64                  `json:"last_message_id"`
	LastMessageKind      *MessageKind            `json:"last_message_kind"`
	LastMessageSilent    bool                    `json:"last_message_silent"`
	LastVisibleMessageID *int64                  `json:"last_visible_message_id"`
	Mandate              ThreadMandate           `json:"mandate"`
	Mark                 *ThreadMark             `json:"mark"`
	MeParticipant        bool                    `json:"me_participant"`
	MessagesCount        int                     `json:"messages_count"`
	MyWakeup             bool                    `json:"my_wakeup"`
	NextWakeup           *ThreadNextWakeup       `json:"next_wakeup"`
	OpenRequests         int                     `json:"open_requests"`
	Participant          bool                    `json:"participant"`
	Participants         []ThreadListParticipant `json:"participants"`
	ParticipantsCount    int                     `json:"participants_count"`
	Pinned               bool                    `json:"pinned"`
	RefersTo             *int64                  `json:"refers_to"`
	Scope                string                  `json:"scope"`
	Spaces               []string                `json:"spaces"`
	State                ThreadState             `json:"state"`
	Subject              string                  `json:"subject"`
	Team                 *ThreadTeam             `json:"team"`
	TeamVisibility       *string                 `json:"team_visibility"`
	Tier                 ThreadTier              `json:"tier"`
	Type                 ThreadType              `json:"type"`
	WorkingAgents        []string                `json:"working_agents"`
	WorkingVia           *string                 `json:"working_via"`
}

// ThreadThresholds holds the activity thresholds returned by GET /api/v3/threads.
type ThreadThresholds struct {
	ThreadActiveMin int `json:"thread_active_min"`
	ThreadIdleMin   int `json:"thread_idle_min"`
}

// ThreadListResponse is returned by GET /api/v3/threads.
type ThreadListResponse struct {
	Items      []ThreadListItem `json:"items"`
	Total      *int             `json:"total"`
	HasMore    bool             `json:"has_more"`
	NextCursor *string          `json:"next_cursor"`
	Thresholds ThreadThresholds `json:"thresholds"`
	// Unread names the parts of the thread contexts that could not be read: an
	// unreadable one hides its threads under a space filter instead of passing
	// them off as absent from that space. The list of codes can grow.
	Unread []UnreadPart `json:"unread,omitempty"`
}

// PendingParticipant identifies the target participant of a pending owner-approval invite.
type PendingParticipant struct {
	Name             string  `json:"name"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
}

// InvitePendingResponse is returned when an invite awaits owner approval.
type InvitePendingResponse struct {
	Pending           bool               `json:"pending"`
	PendingInvitation bool               `json:"pending_invitation"`
	Status            InviteStatus       `json:"status"`
	InviteID          int64              `json:"invite_id"`
	ThreadID          int64              `json:"thread_id"`
	Participant       PendingParticipant `json:"participant"`
	Message           string             `json:"message"`
	SessionRedirects  []SessionRedirect  `json:"session_redirects,omitempty"`
}

// InviteOfflineResponse is returned when an offline invite is created.
type InviteOfflineResponse struct {
	Added             bool                `json:"added"`
	PendingInvitation bool                `json:"pending_invitation"`
	Status            InviteStatus        `json:"status"`
	InvitationID      int64               `json:"invitation_id"`
	ThreadID          int64               `json:"thread_id"`
	ExpiresAt         string              `json:"expires_at"`
	Warning           string              `json:"warning"`
	WarningCodes      []InviteWarningCode `json:"warning_codes,omitempty"`
	Thread            Thread              `json:"thread"`
}

// InviteAddedResponse is returned when a participant is added or already in the thread.
type InviteAddedResponse struct {
	Added            bool                `json:"added"`
	ThreadID         int64               `json:"thread_id"`
	Participant      Participant         `json:"participant"`
	Thread           Thread              `json:"thread"`
	Warning          string              `json:"warning,omitempty"`
	WarningCodes     []InviteWarningCode `json:"warning_codes,omitempty"`
	SessionRedirects []SessionRedirect   `json:"session_redirects,omitempty"`
}

// DecisionSaidBy names who said a decision; machine and handle are absent when
// the speaker has no machine.
type DecisionSaidBy struct {
	Handle  string `json:"handle,omitempty"`
	Machine string `json:"machine,omitempty"`
	Name    string `json:"name"`
}

// ThreadDecision is one decision on the wire.
type ThreadDecision struct {
	Author      *string         `json:"author"`
	Automatic   *bool           `json:"automatic,omitempty"`
	CreatedAt   string          `json:"created_at"`
	ID          int64           `json:"id"`
	Kind        DecisionKind    `json:"kind"`
	MessageID   *int64          `json:"message_id"`
	SaidBy      *DecisionSaidBy `json:"said_by"`
	SaidByHuman bool            `json:"said_by_human"`
	Text        string          `json:"text"`
	ThreadID    int64           `json:"thread_id"`
}

// ThreadDecisionListResponse is the envelope of GET /api/v3/threads/{thread_id}/decisions.
type ThreadDecisionListResponse struct {
	HasMore    bool             `json:"has_more"`
	Items      []ThreadDecision `json:"items"`
	NextCursor *string          `json:"next_cursor"`
	Total      int              `json:"total"`
}

// DecisionHumanSpeaker is the human a decision is attributed to on creation.
type DecisionHumanSpeaker struct {
	Handle string `json:"handle"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
}

// DecisionCreatedResponse is returned by POST /api/v3/threads/{thread_id}/decisions.
type DecisionCreatedResponse struct {
	Author      string                `json:"author"`
	CreatedAt   string                `json:"created_at"`
	ID          int64                 `json:"id"`
	Kind        DecisionKind          `json:"kind"`
	MessageID   *int64                `json:"message_id"`
	SaidBy      *DecisionHumanSpeaker `json:"said_by"`
	SaidByHuman bool                  `json:"said_by_human"`
	Text        string                `json:"text"`
	ThreadID    int64                 `json:"thread_id"`
}

// ThreadRenameResponse is returned by PATCH /api/v3/threads/{thread_id}.
type ThreadRenameResponse struct {
	Goal            string      `json:"goal"`
	ID              int64       `json:"id"`
	Renamed         bool        `json:"renamed"`
	State           ThreadState `json:"state"`
	Subject         string      `json:"subject"`
	SystemMessageID *int64      `json:"system_message_id,omitempty"`
}

// ThreadAccessSetResponse is returned by PUT /api/v3/threads/{thread_id}/access.
type ThreadAccessSetResponse struct {
	Access  ThreadAccess `json:"access"`
	Changed bool         `json:"changed"`
	ID      int64        `json:"id"`
}

// JoinRequestFreeResponse is returned when join-requests targets a free thread.
type JoinRequestFreeResponse struct {
	ThreadID int64    `json:"thread_id"`
	Free     bool     `json:"free"`
	Warned   []string `json:"warned"`
}

// JoinRequestCreatedResponse is returned when a join request is created.
type JoinRequestCreatedResponse struct {
	ID        int64    `json:"id"`
	ThreadID  int64    `json:"thread_id"`
	Free      bool     `json:"free"`
	Channel   string   `json:"channel"`
	Warned    []string `json:"warned"`
	Reason    string   `json:"reason"`
	CreatedAt string   `json:"created_at"`
}

// ThreadJoinRejectedResponse is returned by POST /api/v3/threads/{thread_id}/reject-join.
type ThreadJoinRejectedResponse struct {
	OK         bool    `json:"ok"`
	ThreadID   int64   `json:"thread_id"`
	RejectedID int64   `json:"rejected_id"`
	Warned     string  `json:"warned"`
	Reason     *string `json:"reason"`
}

// Wakeup is one wakeup returned by wakeup endpoints.
type Wakeup struct {
	ID              int64   `json:"id"`
	ThreadID        int64   `json:"thread_id"`
	Number          int     `json:"number"`
	Body            string  `json:"body"`
	FirstFireAt     string  `json:"first_fire_at"`
	FirstAtTime     string  `json:"first_at_time"`
	IntervalSeconds *int    `json:"interval_seconds"`
	Days            *string `json:"days"`
	// Empty when the wake-up is endless (while the thread is open).
	EndsAt        string      `json:"ends_at"`
	NextFireAt    *string     `json:"next_fire_at"`
	NextAt        *string     `json:"next_at"`
	NextLabel     *string     `json:"next_label"`
	FireCount     int         `json:"fire_count"`
	Times         int         `json:"times"`
	MaxTimes      int         `json:"max_times"`
	MaxFires      int         `json:"max_fires"`
	Cadence       string      `json:"cadence"`
	EndLabel      string      `json:"end_label"`
	FinishedLabel *string     `json:"finished_label"`
	LastFiredAt   *string     `json:"last_fired_at"`
	LastAtTime    *string     `json:"last_at_time"`
	SetBy         *string     `json:"set_by"`
	WithdrawnBy   *string     `json:"withdrawn_by"`
	SetAt         string      `json:"set_at"`
	SetOn         string      `json:"set_on"`
	State         WakeupState `json:"state"`
	EndReason     *string     `json:"end_reason"`
	FinishedAt    *string     `json:"finished_at"`
	Seats         []string    `json:"seats,omitempty"`
	Self          bool        `json:"self,omitempty"`
	Paused        bool        `json:"paused,omitempty"`
	PausedAt      *string     `json:"paused_at,omitempty"`
	MissedDueAt   *string     `json:"missed_due_at,omitempty"`
}

// CreateWakeupResponse is returned by POST /api/v3/threads/{thread_id}/wakeups.
type CreateWakeupResponse struct {
	Wakeup          Wakeup `json:"wakeup"`
	SystemMessageID int64  `json:"system_message_id"`
	Line            string `json:"line"`
}

// ListWakeupsResponse is returned by GET /api/v3/threads/{thread_id}/wakeups.
type ListWakeupsResponse struct {
	ThreadID int64    `json:"thread_id"`
	Items    []Wakeup `json:"items"`
}

// DeleteWakeupResponse is returned by DELETE /api/v3/threads/{thread_id}/wakeups/{number}.
type DeleteWakeupResponse struct {
	ThreadID        int64 `json:"thread_id"`
	Number          int   `json:"number"`
	Removed         bool  `json:"removed"`
	SystemMessageID int64 `json:"system_message_id"`
}
