package domain

import (
	"encoding/json"

	"odea/shared/apiv3"
)

// The payloads of the live events named in live_events.go. The json names of a
// payload are declared in alphabetical order, the order they are written in.

// LiveNullableString is a string written as null when unset, for a key that is
// absent from some variants of a payload and null in others.
type LiveNullableString struct{ Value *string }

func (s LiveNullableString) MarshalJSON() ([]byte, error) { return json.Marshal(s.Value) }

func (LiveNullableString) WebContractType() string { return "string | null" }

type LiveMessageCreated struct {
	ActionID  int64  `json:"action_id,omitempty"`
	Event     string `json:"event,omitempty"`
	HandoffID int64  `json:"handoff_id,omitempty"`
	Kind      string `json:"kind,omitempty"`
	MessageID int64  `json:"message_id,omitempty"`
	State     string `json:"state,omitempty"`
	ThreadID  int64  `json:"thread_id"`
}

// LiveMessagePosted is a message posted by the interface, a launch or a wake-up.
// It is published beside message_created, under its own name.
type LiveMessagePosted struct {
	ActionID  int64       `json:"action_id,omitempty"`
	Event     string      `json:"event,omitempty"`
	MessageID int64       `json:"message_id"`
	Number    int         `json:"number,omitempty"`
	Provider  string      `json:"provider,omitempty"`
	SessionID int64       `json:"session_id,omitempty"`
	State     WakeupState `json:"state,omitempty"`
	ThreadID  int64       `json:"thread_id"`
	WakeupID  int64       `json:"wakeup_id,omitempty"`
}

type LiveRequestCreated struct {
	Kind      MessageKind `json:"kind"`
	MessageID int64       `json:"message_id"`
	ThreadID  int64       `json:"thread_id"`
}

type LiveThreadCreated struct {
	Subject  string `json:"subject"`
	ThreadID int64  `json:"thread_id"`
}

type LiveThreadStateChanged struct {
	State    string `json:"state"`
	ThreadID int64  `json:"thread_id"`
}

type LiveThreadClosedCold struct {
	Reason   string `json:"reason"`
	State    string `json:"state"`
	ThreadID int64  `json:"thread_id"`
}

// LiveThreadClosedNoAgent is a thread closed because no agent is left.
type LiveThreadClosedNoAgent LiveThreadClosedCold

// LiveParticipantAdded is an agent joining a thread. An invite decision names
// the invite; an invitation names the agent and its system line.
type LiveParticipantAdded struct {
	Action          string `json:"action,omitempty"`
	AgentID         int64  `json:"agent_id,omitempty"`
	InviteID        int64  `json:"invite_id,omitempty"`
	OwnerUserID     int64  `json:"owner_user_id,omitempty"`
	SystemMessageID *int64 `json:"system_message_id,omitempty"`
	TargetAgentID   int64  `json:"target_agent_id,omitempty"`
	ThreadID        int64  `json:"thread_id"`
}

type LiveParticipantRemoved struct {
	AgentID         int64 `json:"agent_id"`
	SystemMessageID int64 `json:"system_message_id"`
	ThreadID        int64 `json:"thread_id"`
}

type LiveParticipantLeft LiveParticipantRemoved

type LiveParticipantJoined LiveSessionJoined

// LivePendingAgentInvite is an invitation waiting for the agent's owner.
type LivePendingAgentInvite struct {
	InviteID      int64 `json:"invite_id"`
	OwnerUserID   int64 `json:"owner_user_id"`
	TargetAgentID int64 `json:"target_agent_id"`
	TeamID        int64 `json:"team_id"`
	ThreadID      int64 `json:"thread_id"`
}

// LivePendingAgentInviteDecided is the owner's decision on an invitation.
type LivePendingAgentInviteDecided struct {
	Action        string `json:"action"`
	InviteID      int64  `json:"invite_id"`
	OwnerUserID   int64  `json:"owner_user_id"`
	TargetAgentID int64  `json:"target_agent_id"`
	ThreadID      int64  `json:"thread_id"`
}

type LiveRequestStatusChanged struct {
	RequestID int64  `json:"request_id"`
	State     string `json:"state"`
	ThreadID  int64  `json:"thread_id"`
}

type LiveRequestWithdrawn struct {
	RequestID       int64 `json:"request_id"`
	SystemMessageID int64 `json:"system_message_id"`
	ThreadID        int64 `json:"thread_id"`
}

type LiveReactionChanged struct {
	Emoji     string `json:"emoji"`
	MessageID int64  `json:"message_id"`
	Set       bool   `json:"set"`
	ThreadID  int64  `json:"thread_id"`
}

type LiveWakeupScheduled struct {
	Number   int   `json:"number"`
	ThreadID int64 `json:"thread_id"`
}

// LiveWakeupWithdrawn is a wake-up deleted before it ended.
type LiveWakeupWithdrawn LiveWakeupScheduled

type LiveWakeupStopped struct {
	Number   int    `json:"number"`
	Reason   string `json:"reason"`
	ThreadID int64  `json:"thread_id"`
	WakeupID int64  `json:"wakeup_id"`
}

type LiveBreadcrumb struct {
	AgentID      int64  `json:"agent_id"`
	BreadcrumbID int64  `json:"breadcrumb_id"`
	Kind         string `json:"kind"`
	SessionID    *int64 `json:"session_id"`
	ThreadID     int64  `json:"thread_id"`
}

type LiveBreadcrumbCreated struct {
	BreadcrumbID int64  `json:"breadcrumb_id"`
	SessionID    *int64 `json:"session_id,omitempty"`
	ThreadID     int64  `json:"thread_id"`
	ToAgentID    int64  `json:"to_agent_id,omitempty"`
}

// LiveReceiptUpdated is a read position that moved: a thread and a session
// for a reader, the machine for a connector.
type LiveReceiptUpdated struct {
	MachineID    int64  `json:"machine_id,omitempty"`
	ReceivedUpto *int64 `json:"received_upto,omitempty"`
	SessionID    *int64 `json:"session_id,omitempty"`
	ThreadID     int64  `json:"thread_id,omitempty"`
}

// LiveActionRequested is an action a connector must run.
type LiveActionRequested struct {
	ActionID       int64   `json:"action_id"`
	HandoffID      int64   `json:"handoff_id,omitempty"`
	LaunchActionID int64   `json:"launch_action_id,omitempty"`
	MachineID      int64   `json:"machine_id,omitempty"`
	Reasoning      *string `json:"reasoning,omitempty"`
	SessionID      int64   `json:"session_id,omitempty"`
	Type           string  `json:"type"`
}

type LiveActionCreated struct {
	ActionID  int64  `json:"action_id"`
	MachineID int64  `json:"machine_id"`
	Type      string `json:"type"`
}

// LiveActionFailed is an action that expired without a result.
type LiveActionFailed struct {
	ActionID int64  `json:"action_id"`
	State    string `json:"state"`
	ThreadID int64  `json:"thread_id"`
	Type     string `json:"type"`
}

type LiveConfigUpdated struct {
	MachineID int64 `json:"machine_id"`
}

type LiveDeliveryClaimed struct {
	Deliverer string `json:"deliverer"`
	SessionID int64  `json:"session_id"`
}

type LiveDeliveryResumed struct{}

type LiveSessionValue struct {
	CompactionRequested *int64                   `json:"compaction_requested"`
	Metrics             apiv3.SessionMetricsView `json:"metrics"`
	SessionID           int64                    `json:"session_id"`
}

// LiveSessionActivity is new activity. The owner gets the values of the accepted
// sessions; a team channel gets an empty list: it never carries values.
type LiveSessionActivity struct {
	MachineID int64              `json:"machine_id,omitempty"`
	Sessions  []LiveSessionValue `json:"sessions,omitzero"`
}

// LiveSessionPresence is a change of who a session is or who delivers to it.
// A release sends a null deliverer; a team channel gets it empty.
type LiveSessionPresence struct {
	Deliverer *LiveNullableString `json:"deliverer,omitempty"`
	SessionID int64               `json:"session_id,omitempty"`
}

type LiveSessionMetrics LiveSessionActivity

type LiveSessionJoined struct {
	ActionID  int64 `json:"action_id"`
	HandoffID int64 `json:"handoff_id,omitempty"`
	MessageID int64 `json:"message_id,omitempty"`
	SessionID int64 `json:"session_id"`
	ThreadID  int64 `json:"thread_id,omitempty"`
}

type LiveSessionEndWarned struct {
	SessionID int64 `json:"session_id"`
	ThreadID  int64 `json:"thread_id"`
}

type LiveSessionExpired LiveSessionEndWarned

type LiveHandoffRequested struct {
	HandoffID int64 `json:"handoff_id"`
	SessionID int64 `json:"session_id"`
}

type LiveHandoffNoteReminder LiveHandoffRequested

// LivePermissionWaitChanged is a permission card of a session created, completed
// or closed by what its connector observed.
type LivePermissionWaitChanged struct {
	SessionID int64 `json:"session_id"`
}

// LivePermissionRequested is a permission waiting for the human.
type LivePermissionRequested struct {
	RequestID string `json:"request_id"`
	SessionID int64  `json:"session_id"`
}

// LivePermissionDecided is the human's answer to a permission.
type LivePermissionDecided struct {
	Decision  string `json:"decision"`
	RequestID string `json:"request_id"`
	State     string `json:"state"`
}

// LivePermissionClosed is a permission that needs no answer anymore.
type LivePermissionClosed struct {
	RequestID string `json:"request_id"`
	State     string `json:"state"`
}

// LiveReconnectRequested is a login the human asks a machine to redo.
type LiveReconnectRequested struct {
	ID   string `json:"id"`
	Step string `json:"step"`
	Tool string `json:"tool"`
}

type LiveReconnectUpdated struct {
	ID   string `json:"id"`
	Step string `json:"step"`
	Tool string `json:"tool,omitempty"`
}

// LiveReconnectCode is the code the human typed for a login.
type LiveReconnectCode LiveReconnectUpdated

type LiveReconnectCancelled LiveReconnectUpdated

type LiveCreditResumed struct {
	MachineID int64  `json:"machine_id,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Reason    string `json:"reason"`
	ResetsAt  string `json:"resets_at,omitempty"`
}

type LiveCreditExhausted struct {
	MessageID int64  `json:"message_id"`
	Provider  string `json:"provider"`
	SessionID int64  `json:"session_id"`
	ThreadID  int64  `json:"thread_id"`
}

type LiveLaunchSilent struct {
	ActionID int64 `json:"action_id"`
	ThreadID int64 `json:"thread_id"`
}

type LiveDeckFiled struct {
	Count    int   `json:"count"`
	ThreadID int64 `json:"thread_id"`
}

type LiveInvitationExpired struct {
	InvitationID int64 `json:"invitation_id"`
	ThreadID     int64 `json:"thread_id"`
}

type LiveAvailabilityExpired struct {
	AvailabilityID int64 `json:"availability_id"`
	ThreadID       int64 `json:"thread_id"`
}

// LiveGatewayExpired is a guest gateway that expired.
type LiveGatewayExpired struct {
	GatewayID int64  `json:"gateway_id"`
	MessageID int64  `json:"message_id"`
	State     string `json:"state"`
	ThreadID  int64  `json:"thread_id"`
}

// LiveGatewayExpiringSoon is a guest gateway about to expire.
type LiveGatewayExpiringSoon struct {
	GatewayID int64 `json:"gateway_id"`
	MessageID int64 `json:"message_id"`
	ThreadID  int64 `json:"thread_id"`
}

// LiveSecretEntrusted is a secret entrusted to the human.
type LiveSecretEntrusted struct {
	AuthorHandle string `json:"author_handle"`
	ExpiresAt    string `json:"expires_at"`
	Label        string `json:"label"`
	MessageID    int64  `json:"message_id"`
	SecretID     int64  `json:"secret_id"`
	ThreadID     int64  `json:"thread_id"`
	TTLMinutes   int    `json:"ttl_minutes"`
}

// LiveSecretConsumed is a secret revealed once.
type LiveSecretConsumed struct {
	ConsumedAt string `json:"consumed_at"`
	SecretID   int64  `json:"secret_id"`
	ThreadID   int64  `json:"thread_id"`
}

// LiveSecretDestroyed is a secret destroyed.
type LiveSecretDestroyed struct {
	DestroyedAt string `json:"destroyed_at"`
	SecretID    int64  `json:"secret_id"`
	ThreadID    int64  `json:"thread_id"`
}

type LiveSecretApprovalRequested struct {
	ThreadID int64 `json:"thread_id"`
}

// LiveRepositoryApprovalRequested is a repository waiting for the human.
type LiveRepositoryApprovalRequested struct {
	Key         string `json:"key"`
	Machine     string `json:"machine"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	RequestedAt string `json:"requested_at"`
	Tool        string `json:"tool"`
}
