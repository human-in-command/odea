package apiv3

import "encoding/json"

// RequesterKind identifies who requested an action or handoff.
type RequesterKind string

// Requester kinds.
const (
	RequesterKindAgent    RequesterKind = "agent"
	RequesterKindHuman    RequesterKind = "human"
	RequesterKindOperator RequesterKind = "operator"
)

// AllRequesterKinds returns every requester kind.
func AllRequesterKinds() []RequesterKind {
	return []RequesterKind{RequesterKindAgent, RequesterKindHuman, RequesterKindOperator}
}

// Valid reports whether k is one of the closed list.
func (k RequesterKind) Valid() bool {
	switch k {
	case RequesterKindAgent, RequesterKindHuman, RequesterKindOperator:
		return true
	default:
		return false
	}
}

// ActionState is the lifecycle state of a connector action (actions.state).
type ActionState string

// Action states.
const (
	ActionStateRequested  ActionState = "requested"
	ActionStateRejected   ActionState = "rejected"
	ActionStateInProgress ActionState = "in_progress"
	ActionStateDone       ActionState = "done"
	ActionStateFailed     ActionState = "failed"
	ActionStateCancelled  ActionState = "cancelled"
)

// AllActionStates returns every action state.
func AllActionStates() []ActionState {
	return []ActionState{
		ActionStateRequested,
		ActionStateRejected,
		ActionStateInProgress,
		ActionStateDone,
		ActionStateFailed,
		ActionStateCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s ActionState) Valid() bool {
	switch s {
	case ActionStateRequested, ActionStateRejected, ActionStateInProgress,
		ActionStateDone, ActionStateFailed, ActionStateCancelled:
		return true
	default:
		return false
	}
}

// DeckAccessMode is the attachment access mode of a deck on a thread.
type DeckAccessMode string

// Deck attachment access modes.
const (
	DeckAccessModeEdit DeckAccessMode = "edit"
	DeckAccessModeRead DeckAccessMode = "read"
)

// AllDeckAccessModes returns every deck attachment access mode.
func AllDeckAccessModes() []DeckAccessMode {
	return []DeckAccessMode{DeckAccessModeEdit, DeckAccessModeRead}
}

// Valid reports whether m is one of the closed list.
func (m DeckAccessMode) Valid() bool {
	switch m {
	case DeckAccessModeEdit, DeckAccessModeRead:
		return true
	default:
		return false
	}
}

// AttachedDocSummary is a compact descriptor of a document attached during
// thread creation or session spawn, used in spawn instructions.
type AttachedDocSummary struct {
	ID         int64          `json:"id"`
	Title      string         `json:"title"`
	AccessMode DeckAccessMode `json:"access_mode"`
}

// OutputSchema is a lightweight JSON Schema node supporting required properties
// and scalar, array, and object types.
type OutputSchema struct {
	Type                 string                   `json:"type,omitempty"`
	Description          string                   `json:"description,omitempty"`
	Properties           map[string]*OutputSchema `json:"properties,omitempty"`
	Required             []string                 `json:"required,omitempty"`
	Items                *OutputSchema            `json:"items,omitempty"`
	AdditionalProperties *bool                    `json:"additionalProperties,omitempty"`
	Enum                 []any                    `json:"enum,omitempty"`
}

// TaskContract is the persisted JSONB contract stored on sessions.task_contract.
type TaskContract struct {
	OutputSchema OutputSchema `json:"output_schema"`
}

// Action is the wire representation of a connector action.
type Action struct {
	ID                   int64                `json:"id"`
	Type                 string               `json:"type"`
	TargetSessionID      *int64               `json:"target_session_id"`
	TargetInstallationID *int64               `json:"target_installation_id"`
	TargetToolAccountID  *int64               `json:"target_tool_account_id"`
	RequesterKind        RequesterKind        `json:"requester_kind"`
	RequesterHandle      string               `json:"requester_handle"`
	OriginThreadID       *int64               `json:"origin_thread_id"`
	Depth                int                  `json:"depth"`
	State                ActionState          `json:"state"`
	Parameters           json.RawMessage      `json:"parameters"`
	Result               json.RawMessage      `json:"result"`
	RequestedAt          string               `json:"requested_at"`
	FinishedAt           *string              `json:"finished_at"`
	ThreadID             *int64               `json:"thread_id,omitempty"`
	BriefMessageID       *int64               `json:"brief_message_id,omitempty"`
	Tool                 *string              `json:"tool,omitempty"`
	AttachedDocs         []AttachedDocSummary `json:"attached_docs,omitempty"`
	TaskContract         *TaskContract        `json:"task_contract,omitempty"`
}

// ConnectorActionsResponse is returned by GET /api/v3/connector/actions.
type ConnectorActionsResponse struct {
	Actions       []Action `json:"actions"`
	Items         []Action `json:"items"`
	ServerTime    string   `json:"server_time"`
	Configuration *string  `json:"configuration,omitempty"`
	ServedVersion *string  `json:"served_version,omitempty"`
}

// ConnectorActionResultResponse is returned by POST /api/v3/connector/actions/{action_id}/result.
type ConnectorActionResultResponse struct {
	Action Action `json:"action"`
}

// ReconnectStep is the step of an interactive tool reconnection flow.
type ReconnectStep string

// Reconnect flow steps.
const (
	ReconnectStepRequest      ReconnectStep = "request"
	ReconnectStepLink         ReconnectStep = "link"
	ReconnectStepCode         ReconnectStep = "code"
	ReconnectStepVerification ReconnectStep = "verification"
	ReconnectStepDone         ReconnectStep = "done"
	ReconnectStepFailed       ReconnectStep = "failed"
	ReconnectStepExpired      ReconnectStep = "expired"
	ReconnectStepCancelled    ReconnectStep = "cancelled"
)

// AllReconnectSteps returns every reconnect flow step.
func AllReconnectSteps() []ReconnectStep {
	return []ReconnectStep{
		ReconnectStepRequest,
		ReconnectStepLink,
		ReconnectStepCode,
		ReconnectStepVerification,
		ReconnectStepDone,
		ReconnectStepFailed,
		ReconnectStepExpired,
		ReconnectStepCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s ReconnectStep) Valid() bool {
	switch s {
	case ReconnectStepRequest, ReconnectStepLink, ReconnectStepCode,
		ReconnectStepVerification, ReconnectStepDone, ReconnectStepFailed,
		ReconnectStepExpired, ReconnectStepCancelled:
		return true
	default:
		return false
	}
}

// ReconnectStream is the wire representation of a machine tool reconnection flow.
type ReconnectStream struct {
	ID           string        `json:"id"`
	MachineID    int64         `json:"machine_id"`
	Tool         string        `json:"tool"`
	Step         ReconnectStep `json:"step"`
	URL          *string       `json:"url"`
	UserCode     *string       `json:"user_code"`
	AwaitingCode bool          `json:"awaiting_code"`
	Code         *string       `json:"code"`
	Message      *string       `json:"message"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
	FinishedAt   *string       `json:"finished_at"`
}

// ReconnectFlowResponse is returned by GET /api/v3/connector/reconnect and
// POST /api/v3/ui/machines/{machine_id}/reconnect.
type ReconnectFlowResponse struct {
	Flow *ReconnectStream `json:"flow"`
}

// ReconnectStepResponse is returned by POST /api/v3/connector/reconnect/{id}.
type ReconnectStepResponse struct {
	OK   bool            `json:"ok"`
	Flow ReconnectStream `json:"flow"`
}

// RotationResponse is returned by POST /api/v3/connector/rotation.
type RotationResponse struct {
	Renewed bool    `json:"renewed"`
	NextAt  string  `json:"next_at"`
	Token   *string `json:"token,omitempty"`
}

// PermissionRequestState is the lifecycle state of a permission wait request.
type PermissionRequestState string

// Permission request states.
const (
	PermissionRequestStateOpen              PermissionRequestState = "open"
	PermissionRequestStateAllowed           PermissionRequestState = "allowed"
	PermissionRequestStateDenied            PermissionRequestState = "denied"
	PermissionRequestStateExpired           PermissionRequestState = "expired"
	PermissionRequestStateAnsweredElsewhere PermissionRequestState = "answered_elsewhere"
	PermissionRequestStateWithdrawn         PermissionRequestState = "withdrawn"
	PermissionRequestStateCancelled         PermissionRequestState = "cancelled"
)

// AllPermissionRequestStates returns every permission request state.
func AllPermissionRequestStates() []PermissionRequestState {
	return []PermissionRequestState{
		PermissionRequestStateOpen,
		PermissionRequestStateAllowed,
		PermissionRequestStateDenied,
		PermissionRequestStateExpired,
		PermissionRequestStateAnsweredElsewhere,
		PermissionRequestStateWithdrawn,
		PermissionRequestStateCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s PermissionRequestState) Valid() bool {
	switch s {
	case PermissionRequestStateOpen, PermissionRequestStateAllowed, PermissionRequestStateDenied,
		PermissionRequestStateExpired, PermissionRequestStateAnsweredElsewhere,
		PermissionRequestStateWithdrawn, PermissionRequestStateCancelled:
		return true
	default:
		return false
	}
}

// PermissionDecision is the owner decision recorded on a permission request.
type PermissionDecision string

// Permission decisions.
const (
	PermissionDecisionAllow PermissionDecision = "allow"
	PermissionDecisionDeny  PermissionDecision = "deny"
)

// AllPermissionDecisions returns every permission decision.
func AllPermissionDecisions() []PermissionDecision {
	return []PermissionDecision{PermissionDecisionAllow, PermissionDecisionDeny}
}

// Valid reports whether d is one of the closed list.
func (d PermissionDecision) Valid() bool {
	switch d {
	case PermissionDecisionAllow, PermissionDecisionDeny:
		return true
	default:
		return false
	}
}

// PutPermissionResponse is returned by PUT /api/v3/connector/permissions.
type PutPermissionResponse struct {
	OK        bool                   `json:"ok"`
	ID        int64                  `json:"id"`
	RequestID string                 `json:"request_id"`
	State     PermissionRequestState `json:"state"`
}

// PermissionAnswerResponse is returned by GET /api/v3/connector/permissions/{id}/answer.
type PermissionAnswerResponse struct {
	RequestID   string                 `json:"request_id"`
	State       PermissionRequestState `json:"state"`
	Decision    *PermissionDecision    `json:"decision"`
	Reason      *string                `json:"reason"`
	InputSHA256 *string                `json:"input_sha256"`
	DecidedAt   *string                `json:"decided_at"`
}
