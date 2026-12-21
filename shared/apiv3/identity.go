package apiv3

// ActorKind identifies the authentication class of an incoming request.
type ActorKind string

// Actor kinds.
const (
	ActorAnonymous ActorKind = "anonymous"
	ActorMachine   ActorKind = "machine"
	ActorSession   ActorKind = "session"
	ActorOperator  ActorKind = "operator"
	ActorGateway   ActorKind = "gateway"
)

// AllActorKinds returns every actor kind.
func AllActorKinds() []ActorKind {
	return []ActorKind{
		ActorAnonymous,
		ActorMachine,
		ActorSession,
		ActorOperator,
		ActorGateway,
	}
}

// Valid reports whether k is one of the closed list.
func (k ActorKind) Valid() bool {
	switch k {
	case ActorAnonymous, ActorMachine, ActorSession, ActorOperator, ActorGateway:
		return true
	default:
		return false
	}
}

// MessageDisplay is the display size hint of a thread message.
type MessageDisplay string

// Message display modes.
const (
	MessageDisplayInline MessageDisplay = "inline"
	MessageDisplayLarge  MessageDisplay = "large"
)

// AllMessageDisplays returns every message display mode.
func AllMessageDisplays() []MessageDisplay {
	return []MessageDisplay{MessageDisplayInline, MessageDisplayLarge}
}

// Valid reports whether d is one of the closed list.
func (d MessageDisplay) Valid() bool {
	switch d {
	case MessageDisplayInline, MessageDisplayLarge:
		return true
	default:
		return false
	}
}

// ActorIdentity is the actor identity wire shape. An external actor shows its
// public name only: handle, machine, repo and session code are null, and the
// owner and reference keys appear only when set. An internal actor never
// carries the external keys.
type ActorIdentity struct {
	AgentType        string  `json:"agent_type"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         *bool   `json:"external,omitempty"`
	Handle           *string `json:"handle"`
	Machine          *string `json:"machine"`
	Name             string  `json:"name"`
	OwnerDisplayName string  `json:"owner_display_name,omitempty"`
	PublicNameSource string  `json:"public_name_source,omitempty"`
	Ref              string  `json:"ref,omitempty"`
	Repo             *string `json:"repo"`
	SessionCode      *string `json:"session_code"`
	SessionID        *int64  `json:"session_id"`
	SessionRole      string  `json:"session_role"`
}

// AgentIdentity is how an agent shows to a viewer: who they are, and, for
// their own agents, the account behind the session.
type AgentIdentity struct {
	AccountLabel     *string `json:"account_label,omitempty"`
	AgentType        string  `json:"agent_type"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         bool    `json:"external,omitempty"`
	Handle           *string `json:"handle"`
	Machine          *string `json:"machine"`
	Model            *string `json:"model,omitempty"`
	Name             string  `json:"name"`
	OwnerDisplayName *string `json:"owner_display_name,omitempty"`
	Provider         *string `json:"provider,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	Ref              *string `json:"ref,omitempty"`
	Repo             *string `json:"repo"`
	SessionCode      *string `json:"session_code"`
	SessionID        *int64  `json:"session_id"`
	SessionRole      *string `json:"session_role"`
	ToolAccountID    *int64  `json:"tool_account_id,omitempty"`
}

// CallerMeResponse is returned by GET /api/v3/me for the authenticated caller.
type CallerMeResponse struct {
	AgentID   int64     `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	Code      string    `json:"code,omitempty"`
	Handle    string    `json:"handle"`
	Kind      ActorKind `json:"kind"`
	Login     string    `json:"login"`
	Machine   string    `json:"machine"`
	MachineID int64     `json:"machine_id"`
	SessionID int64     `json:"session_id"`
	UserID    int64     `json:"user_id"`
}

// DisplayPreferenceResponse is returned by GET /api/v3/me/display and
// PUT /api/v3/me/display.
type DisplayPreferenceResponse struct {
	Display MessageDisplay `json:"display"`
}
