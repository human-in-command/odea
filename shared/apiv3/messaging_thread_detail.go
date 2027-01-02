package apiv3

// ThreadWakeup is one wakeup included in a thread detail response.
type ThreadWakeup struct {
	Body      string  `json:"body"`
	Cadence   string  `json:"cadence"`
	Days      *string `json:"days"`
	EndLabel  string  `json:"end_label"`
	EndReason *string `json:"end_reason"`
	// Empty when the wake-up is endless (while the thread is open).
	EndsAt              string               `json:"ends_at"`
	FinishedAt          *string              `json:"finished_at"`
	FinishedLabel       *string              `json:"finished_label"`
	FireCount           int                  `json:"fire_count"`
	FirstAtTime         string               `json:"first_at_time"`
	IntervalSeconds     *int                 `json:"interval_seconds"`
	LastAtTime          *string              `json:"last_at_time"`
	LastDeliveredAt     *string              `json:"last_delivered_at"`
	LastDeliveredCount  *int                 `json:"last_delivered_count"`
	MaxFires            int                  `json:"max_fires"`
	MaxTimes            int                  `json:"max_times"`
	NextAt              *string              `json:"next_at"`
	NextLabel           *string              `json:"next_label"`
	Number              int64                `json:"number"`
	Seats               []string             `json:"seats,omitempty"`
	Self                bool                 `json:"self,omitempty"`
	SetBy               *string              `json:"set_by"`
	SetBySession        *string              `json:"set_by_session"`
	SetOn               string               `json:"set_on"`
	State               WakeupState          `json:"state"`
	Paused              bool                 `json:"paused,omitempty"`
	PausedAt            *string              `json:"paused_at,omitempty"`
	MissedDueAt         *string              `json:"missed_due_at,omitempty"`
	StructureOrigin     *StructureOrigin     `json:"structure_origin,omitempty"`
	StructureAgreements []StructureAgreement `json:"structure_agreements,omitempty"`
	ThreadID            int64                `json:"thread_id"`
	Times               int                  `json:"times"`
}

// PendingInvite is an invitation awaiting an answer in a thread detail response.
type PendingInvite struct {
	Agent            string             `json:"agent"`
	CanDecide        *bool              `json:"can_decide,omitempty"`
	CreatedAt        string             `json:"created_at"`
	ExpiresAt        *string            `json:"expires_at"`
	ID               int64              `json:"id"`
	OwnerName        *string            `json:"owner_name,omitempty"`
	OwnerUserID      *int64             `json:"owner_user_id,omitempty"`
	PublicNameSource *string            `json:"public_name_source,omitempty"`
	RequesterHandle  *string            `json:"requester_handle,omitempty"`
	State            InvitePendingState `json:"state,omitempty"`
	TargetAgentID    int64              `json:"target_agent_id"`
	TargetAgentName  string             `json:"target_agent_name"`
}

// ThreadCaller says whether the caller takes part in the thread.
type ThreadCaller struct {
	Participant bool             `json:"participant"`
	ReadsFrom   *int64           `json:"reads_from"`
	Role        *ParticipantRole `json:"role"`
}

// ThreadDetailMandate is the mandate section of a thread detail response.
type ThreadDetailMandate struct {
	Holder *AgentIdentity    `json:"holder"`
	Mode   ThreadMandateMode `json:"mode"`
	Since  *string           `json:"since"`
}

// ThreadTints holds the colour slots of the repos of a thread.
type ThreadTints struct {
	Colors    map[string]string          `json:"colors"`
	Slots     map[string]int             `json:"slots"`
	Takeovers map[string]SessionTakeover `json:"takeovers"`
	Shades    map[string]int             `json:"shades,omitempty"`
}

// ThreadDetailParticipant holds the shared participant fields of GET /api/v3/threads/{thread_id}.
type ThreadDetailParticipant struct {
	AccountLabel      string          `json:"account_label,omitempty"`
	AddedBy           *string         `json:"added_by"`
	AgentType         string          `json:"agent_type"`
	DisplayName       *string         `json:"display_name,omitempty"`
	Effort            *string         `json:"effort"`
	External          bool            `json:"external,omitempty"`
	Handle            *string         `json:"handle"`
	Hibernated        bool            `json:"hibernated"`
	InTurn            *bool           `json:"in_turn"`
	IsMine            bool            `json:"is_mine"`
	JoinedAt          string          `json:"joined_at"`
	LastMessageAt     *string         `json:"last_message_at,omitempty"`
	LastMessageSinceS *int64          `json:"last_message_since_s,omitempty"`
	Launch            *string         `json:"launch"`
	Level             *CognitiveLevel `json:"level"`
	Machine           *string         `json:"machine"`
	Model             *string         `json:"model"`
	Name              string          `json:"name"`
	OwnerDisplayName  string          `json:"owner_display_name,omitempty"`
	Presence          *string         `json:"presence"`
	PresenceAt        *string         `json:"presence_at"`
	PresenceNote      *string         `json:"presence_note"`
	Provider          string          `json:"provider,omitempty"`
	PublicNameSource  *string         `json:"public_name_source,omitempty"`
	ReadsFrom         int64           `json:"reads_from"`
	Ref               string          `json:"ref,omitempty"`
	Repo              *string         `json:"repo"`
	RequestedLevel    *string         `json:"requested_level"`
	Role              ParticipantRole `json:"role"`
	SessionCode       *string         `json:"session_code"`
	SessionEndedAt    *string         `json:"session_ended_at"`
	SessionID         *int64          `json:"session_id"`
	SessionRole       *string         `json:"session_role"`
	State             *SessionState   `json:"state"`
	TakeoverOf        *string         `json:"takeover_of"`
	ToolAccountID     *int64          `json:"tool_account_id,omitempty"`
	UserID            *int64          `json:"user_id,omitempty"`
	WarningCode       *string         `json:"warning_code"`
}

// ThreadDetail holds the shared fields of GET /api/v3/threads/{thread_id}.
type ThreadDetail struct {
	Access              ThreadAccess              `json:"access"`
	AccessEditable      bool                      `json:"access_editable"`
	AccessReason        *string                   `json:"access_reason"`
	AllSpaces           bool                      `json:"all_spaces"`
	ArchivedAt          *string                   `json:"archived_at"`
	AwaitsMe            bool                      `json:"awaits_me"`
	ClosedAt            *string                   `json:"closed_at"`
	ClosedBy            *string                   `json:"closed_by"`
	ClosedByCreator     *bool                     `json:"closed_by_creator"`
	ClosedReason        *ThreadClosedReason       `json:"closed_reason"`
	Conclusion          *string                   `json:"conclusion"`
	ContextProjects     []string                  `json:"context_projects"`
	CreatedAt           string                    `json:"created_at"`
	CreatedBy           *AgentIdentity            `json:"created_by"`
	CreatedByMe         bool                      `json:"created_by_me"`
	Decisions           []ThreadDecision          `json:"decisions"`
	DecisionsTotal      int                       `json:"decisions_total"`
	EndedWakeups        []ThreadWakeup            `json:"ended_wakeups"`
	Goal                *string                   `json:"goal"`
	GoalDate            *string                   `json:"goal_date"`
	GoalMessagesSince   int                       `json:"goal_messages_since"`
	GoalReviewedAt      *string                   `json:"goal_reviewed_at"`
	GoalReviewedBy      *string                   `json:"goal_reviewed_by"`
	GoalStale           bool                      `json:"goal_stale"`
	HumanName           *string                   `json:"human_name"`
	HumanQuote          *string                   `json:"human_quote"`
	ID                  int64                     `json:"id"`
	LastActivityAt      string                    `json:"last_activity_at"`
	LastMessageID       *int64                    `json:"last_message_id"`
	Mandate             ThreadDetailMandate       `json:"mandate"`
	Me                  ThreadCaller              `json:"me"`
	MeParticipant       bool                      `json:"me_participant"`
	MyWakeup            bool                      `json:"my_wakeup"`
	Participants        []ThreadDetailParticipant `json:"participants"`
	PendingInvitations  []PendingInvite           `json:"pending_invitations"`
	PendingInvites      []PendingInvite           `json:"pending_invites"`
	RefersTo            *int64                    `json:"refers_to"`
	ReopenedAt          *string                   `json:"reopened_at"`
	Scope               string                    `json:"scope"`
	Spaces              []string                  `json:"spaces"`
	State               ThreadState               `json:"state"`
	Steps               ThreadSteps               `json:"steps"`
	StructureOrigin     *StructureOrigin          `json:"structure_origin,omitempty"`
	StructureAgreements []StructureAgreement      `json:"structure_agreements,omitempty"`
	Subject             string                    `json:"subject"`
	SystemMessageID     *int64                    `json:"system_message_id,omitempty"`
	Team                *ThreadTeam               `json:"team"`
	TeamVisibility      *string                   `json:"team_visibility"`
	Tier                ThreadTier                `json:"tier"`
	Tints               ThreadTints               `json:"tints"`
	Type                ThreadType                `json:"type"`
	VisibleTo           []string                  `json:"visible_to"`
	Wakeups             []ThreadWakeup            `json:"wakeups"`
}
