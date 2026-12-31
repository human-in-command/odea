package orchestration

import "encoding/json"

// The request bodies of this package. The `api` tags carry what a type does not
// say; see internal/webcontract.

// machineChoice is what a person says of one thing a machine declares.
type machineChoice string

const (
	machineChoiceConfirmed machineChoice = "confirmed"
	machineChoiceExcluded  machineChoice = "excluded"
)

// freeObject is an object the document accepts whole.
type freeObject map[string]json.RawMessage

// Both are named by tags only.
var (
	_ = [...]machineChoice{machineChoiceConfirmed, machineChoiceExcluded}
	_ freeObject
)

type repositoryEndCheckBody struct {
	_             struct{} `api:"name=SessionEndCheckIn"`
	MergedOnMain  bool     `json:"merged_on_main" api:"default=false"`
	MainBranch    string   `json:"main_branch" api:"max=120,default=main"`
	CommitsCount  int      `json:"commits_count" api:"min=0.0,default=0"`
	CommandAccess bool     `json:"command_access" api:"default=true"`
}

type effortBody struct {
	_         struct{} `api:"name=SessionEffortBody"`
	Reasoning string   `json:"reasoning" api:"required,max=40,min=1"`
}

type launchReasonBody struct {
	Reason string `json:"reason"`
}

type threadLaunchBody struct {
	_              struct{} `api:"name=LaunchIn"`
	OriginThreadID int64    `json:"origin_thread_id" api:"hidden"`
	Machine        string   `json:"machine" api:"required,max=63,min=1"`
	Tool           string   `json:"tool" api:"null,max=40"`
	Model          string   `json:"model" api:"null,max=100"`
	Level          string   `json:"level" api:"null,max=30"`
	ToolAccountID  *int64   `json:"tool_account_id" api:"null"`
	Role           string   `json:"role" api:"required,max=60,min=1"`
	Brief          string   `json:"brief" api:"null"`
	Instruction    string   `json:"instruction" api:"hidden"`
	Message        string   `json:"message" api:"hidden"`
	Repo           string   `json:"repo" api:"hidden"`
	Repository     string   `json:"repository" api:"null,max=100"`
	Project        string   `json:"project" api:"hidden"`
	CWD            string   `json:"cwd" api:"hidden"`
	Folder         string   `json:"folder" api:"null,max=1024"`
	Reasoning      string   `json:"reasoning" api:"null,max=40"`
	Effort         string   `json:"effort" api:"hidden"`
	Isolation      string   `json:"isolation" api:"null,max=20"`
	PromptCacheTTL string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm        bool     `json:"confirm" api:"default=false"`
	// Approves an explicit launch or handoff on a subscription exhausted or paused for quota (refused with 409 account_exhausted otherwise). Separate from confirm.
	ConfirmExhausted bool            `json:"confirm_exhausted" api:"default=false"`
	ConfirmRunning   bool            `json:"confirm_running" api:"hidden"`
	DocIDs           []int64         `json:"doc_ids" api:"hidden"`
	DocReadOnly      bool            `json:"doc_readonly" api:"hidden"`
	ReadOnly         bool            `json:"readonly" api:"hidden"`
	ApprovedBy       int64           `json:"approved_by" api:"hidden"`
	Because          string          `json:"because" api:"hidden"`
	OutputSchema     json.RawMessage `json:"output_schema" api:"hidden"`
	_                string          `api:"unread,name=mode,null,max=20"`
}

type uiThreadLaunchBody struct {
	_                struct{}        `api:"name=UiLaunchIn"`
	OriginThreadID   int64           `json:"origin_thread_id" api:"hidden"`
	Machine          string          `json:"machine" api:"required,max=63,min=1"`
	Tool             string          `json:"tool" api:"null,max=40"`
	Model            string          `json:"model" api:"null,max=100"`
	Level            string          `json:"level" api:"null,max=30"`
	ToolAccountID    *int64          `json:"tool_account_id" api:"null"`
	Role             string          `json:"role" api:"required,max=60,min=1"`
	Brief            string          `json:"brief" api:"null"`
	Repository       string          `json:"repository" api:"null,max=100"`
	Folder           string          `json:"folder" api:"null,max=1024"`
	Reasoning        string          `json:"reasoning" api:"null,max=40"`
	Isolation        string          `json:"isolation" api:"null,max=20"`
	PromptCacheTTL   string          `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm          bool            `json:"confirm" api:"default=false"`
	ConfirmExhausted bool            `json:"confirm_exhausted" api:"default=false"`
	ConfirmRunning   bool            `json:"confirm_running" api:"hidden"`
	DocIDs           []int64         `json:"doc_ids" api:"hidden"`
	DocReadOnly      bool            `json:"doc_readonly" api:"hidden"`
	ApprovedBy       int64           `json:"approved_by" api:"hidden"`
	Because          string          `json:"because" api:"hidden"`
	OutputSchema     json.RawMessage `json:"output_schema" api:"hidden"`
}

type newThreadLaunchBody struct {
	_              struct{} `api:"name=LaunchThreadNewIn"`
	ThreadID       int64    `json:"thread_id" api:"hidden"`
	OriginThreadID int64    `json:"origin_thread_id" api:"hidden"`
	Machine        string   `json:"machine" api:"required,max=63,min=1"`
	Tool           string   `json:"tool" api:"null,max=40"`
	Model          string   `json:"model" api:"null,max=100"`
	Level          string   `json:"level" api:"null,max=30"`
	ToolAccountID  *int64   `json:"tool_account_id" api:"null"`
	Role           string   `json:"role" api:"required,max=60,min=1"`
	Brief          string   `json:"brief" api:"null"`
	Instruction    string   `json:"instruction" api:"hidden"`
	Message        string   `json:"message" api:"hidden"`
	Repo           string   `json:"repo" api:"hidden"`
	Repository     string   `json:"repository" api:"null,max=100"`
	Project        string   `json:"project" api:"hidden"`
	CWD            string   `json:"cwd" api:"hidden"`
	Folder         string   `json:"folder" api:"null,max=1024"`
	Starter        bool     `json:"starter" api:"hidden"`
	Reasoning      string   `json:"reasoning" api:"null,max=40"`
	Effort         string   `json:"effort" api:"hidden"`
	Isolation      string   `json:"isolation" api:"null,max=20"`
	PromptCacheTTL string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm        bool     `json:"confirm" api:"default=false"`
	// Approves an explicit launch or handoff on a subscription exhausted or paused for quota (refused with 409 account_exhausted otherwise). Separate from confirm.
	ConfirmExhausted bool    `json:"confirm_exhausted" api:"default=false"`
	ConfirmRunning   bool    `json:"confirm_running" api:"hidden"`
	DocIDs           []int64 `json:"doc_ids" api:"hidden"`
	DocReadOnly      bool    `json:"doc_readonly" api:"hidden"`
	ReadOnly         bool    `json:"readonly" api:"hidden"`
	ApprovedBy       int64   `json:"approved_by" api:"hidden"`
	Because          string  `json:"because" api:"hidden"`
	// Lightweight JSON Schema (object with required properties and scalar/array/object types) activating ephemeral task worker mode. Accepted strictly for agent sessions; UI endpoints reject it with 403.
	OutputSchema json.RawMessage `json:"output_schema" api:"type=object,null"`
	NewThread    *newThreadBody  `json:"new_thread" api:"required,nonnull"`
	_            string          `api:"unread,name=mode,null,max=20"`
}

type uiNewThreadLaunchBody struct {
	_                struct{}         `api:"name=UiLaunchThreadNewIn"`
	ThreadID         int64            `json:"thread_id" api:"hidden"`
	OriginThreadID   int64            `json:"origin_thread_id" api:"hidden"`
	Machine          string           `json:"machine" api:"required,max=63,min=1"`
	Tool             string           `json:"tool" api:"null,max=40"`
	Model            string           `json:"model" api:"null,max=100"`
	Level            string           `json:"level" api:"null,max=30"`
	ToolAccountID    *int64           `json:"tool_account_id" api:"null"`
	Role             string           `json:"role" api:"required,max=60,min=1"`
	Brief            string           `json:"brief" api:"null"`
	Repository       string           `json:"repository" api:"null,max=100"`
	Folder           string           `json:"folder" api:"null,max=1024"`
	Starter          bool             `json:"starter" api:"default=false"`
	Reasoning        string           `json:"reasoning" api:"null,max=40"`
	Isolation        string           `json:"isolation" api:"null,max=20"`
	PromptCacheTTL   string           `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm          bool             `json:"confirm" api:"default=false"`
	ConfirmExhausted bool             `json:"confirm_exhausted" api:"default=false"`
	ConfirmRunning   bool             `json:"confirm_running" api:"hidden"`
	DocIDs           []int64          `json:"doc_ids" api:"hidden"`
	DocReadOnly      bool             `json:"doc_readonly" api:"hidden"`
	ApprovedBy       int64            `json:"approved_by" api:"hidden"`
	Because          string           `json:"because" api:"hidden"`
	OutputSchema     json.RawMessage  `json:"output_schema" api:"hidden"`
	NewThread        *uiNewThreadBody `json:"new_thread" api:"required,nonnull"`
}

// uiNewThreadBody is the /ui/ new thread; the public newThreadBody keeps its contract.
type uiNewThreadBody struct {
	_            struct{} `api:"name=NewThreadUiIn"`
	Subject      string   `json:"subject" api:"required,max=200,min=1"`
	Goal         string   `json:"goal" api:"null,max=300"`
	Participants []string `json:"participants" api:"max=20"`
	Access       string   `json:"access" api:"null,max=40"`
	TeamID       *int64   `json:"team_id" api:"min=1.0"`
}

type newThreadBody struct {
	_            struct{} `api:"name=NewThreadIn"`
	Subject      string   `json:"subject" api:"required,max=200,min=1"`
	Goal         string   `json:"goal" api:"null,max=300"`
	Participants []string `json:"participants" api:"hidden"`
	Access       string   `json:"access" api:"hidden"`
	TeamID       *int64   `json:"team_id" api:"hidden"`
}

type deliverTaskBody struct {
	_ struct{} `api:"name=SessionDeliverIn,open"`
	// Optional target thread ID; defaults to the session's spawn target thread.
	ThreadID int64 `json:"thread_id" api:"title=-"`
	// Structured JSON object validated against the session's task_contract.output_schema. Mutually exclusive with blocked.
	Output json.RawMessage `json:"output" api:"type=object,title=-"`
	// Explicit blockage reason or question when the worker cannot fulfill the contract. Mutually exclusive with output.
	Blocked string `json:"blocked" api:"title=-"`
	// Optional one-line summary for the posted thread message.
	Summary string `json:"summary" api:"max=200,title=-"`
}

type terminateBody struct {
	Reason string `json:"reason"`
}

type uiTerminateBody struct {
	_       struct{} `api:"name=UiTerminateBody"`
	Comment string   `json:"comment" api:"null"`
}

type handoffNoteBody struct {
	_    struct{} `api:"name=HandoffNoteBody"`
	Note string   `json:"note" api:"required,max=200000"`
}

type handoffBody struct {
	_              struct{} `api:"name=HandoffIn,nullable,optional"`
	Reason         string   `json:"reason" api:"hidden"`
	DelayMinutes   int      `json:"delay_minutes" api:"hidden"`
	Tool           string   `json:"tool" api:"null,max=40"`
	Model          string   `json:"model" api:"null,max=100"`
	Reasoning      string   `json:"reasoning" api:"null,max=40"`
	Effort         string   `json:"effort" api:"hidden"`
	Level          string   `json:"level" api:"hidden"`
	PromptCacheTTL string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm        bool     `json:"confirm" api:"default=false"`
	// Approves an explicit launch or handoff on a subscription exhausted or paused for quota (refused with 409 account_exhausted otherwise). Separate from confirm.
	ConfirmExhausted bool   `json:"confirm_exhausted" api:"default=false"`
	HandoffNote      string `json:"handoff_note" api:"hidden"`
	TriggerKind      string `json:"trigger_kind" api:"hidden"`
	ApprovedBy       int64  `json:"approved_by" api:"hidden"`
	// The successor's subscription, by id. Left out, Odea picks it, and a session on an API-key subscription stays on it.
	ToolAccountID *int64 `json:"tool_account_id" api:"null"`
}

type uiHandoffBody struct {
	_                struct{} `api:"name=UiHandoffBody,nullable"`
	Reason           string   `json:"reason" api:"hidden"`
	DelayMinutes     int      `json:"delay_minutes" api:"hidden"`
	Tool             string   `json:"tool" api:"null,max=40"`
	Model            string   `json:"model" api:"null,max=100"`
	Reasoning        string   `json:"reasoning" api:"null,max=40"`
	Level            string   `json:"level" api:"hidden"`
	PromptCacheTTL   string   `json:"prompt_cache_ttl" api:"null,max=10"`
	Confirm          bool     `json:"confirm" api:"hidden"`
	ConfirmExhausted bool     `json:"confirm_exhausted" api:"default=false"`
	HandoffNote      string   `json:"handoff_note" api:"hidden"`
	TriggerKind      string   `json:"trigger_kind" api:"hidden"`
	ApprovedBy       int64    `json:"approved_by" api:"hidden"`
	ToolAccountID    *int64   `json:"tool_account_id" api:"null"`
}

type reconnectStepBody struct {
	_            struct{} `api:"name=HandedBackIn,open"`
	Step         string   `json:"step" api:"required,enum=link|done|failed"`
	URL          string   `json:"url" api:"null,max=4096"`
	UserCode     string   `json:"user_code" api:"null,max=32"`
	AwaitingCode *bool    `json:"awaiting_code" api:"nonnull,default=false"`
	Message      string   `json:"message" api:"null,max=300"`
}

type acksBody struct {
	_    struct{}  `api:"name=AcksIn"`
	Acks []ackBody `json:"acks" api:"required,max=500"`
}

type ackBody struct {
	_         struct{} `api:"name=AckIn"`
	SessionID int64    `json:"session_id" api:"required"`
	UpTo      string   `json:"up_to" api:"required,max=40,min=3"`
}

type claimDeliveryBody struct {
	_         struct{} `api:"name=DelivererIn"`
	Deliverer string   `json:"deliverer" api:"required,const=connector"`
}

type pendingBody struct {
	_          struct{} `api:"name=WaitIn"`
	MessageIDs []int64  `json:"message_ids" api:"required,max=20,min=1"`
	Since      string   `json:"since" api:"required,max=40,min=3"`
}

type servedWelcomeBody struct {
	_             struct{} `api:"name=WelcomeServedIn"`
	Tool          string   `json:"tool" api:"required,max=40,min=1"`
	Source        string   `json:"source" api:"required,max=20,min=1"`
	Body          string   `json:"body" api:"required,max=64000"`
	Characters    int      `json:"characters" api:"required,min=0.0"`
	Bytes         int      `json:"bytes" api:"required,min=0.0"`
	MaxCharacters int      `json:"max_characters" api:"min=0.0,default=0"`
	MaxBytes      int      `json:"max_bytes" api:"min=0.0,default=0"`
	Short         bool     `json:"short" api:"default=false"`
}

type machineChoicesBody struct {
	_            struct{}          `api:"name=MachineChoiceIn"`
	Tools        map[string]string `json:"tools" api:"items=@machineChoice"`
	Roots        map[string]string `json:"roots" api:"items=@machineChoice"`
	ToolAccounts map[string]string `json:"tool_accounts" api:"items=@machineChoice"`
	Repositories map[string]string `json:"repositories" api:"items=@machineChoice"`
	TrustedRoots map[string]string `json:"trusted_roots" api:"items=@machineChoice"`
}

type connectorWaitBody struct {
	_        struct{}          `api:"name=StreamIn"`
	Wait     *float64          `json:"wait" api:"nonnull,min=0.0,default=25"`
	TimeoutS *float64          `json:"timeout_s" api:"hidden"`
	Limit    int               `json:"limit" api:"null,max=200.0,min=1.0"`
	Sessions []waitSessionBody `json:"sessions" api:"max=200"`
}

type waitSessionBody struct {
	_         struct{} `api:"name=StreamSessionIn"`
	SessionID int64    `json:"session_id" api:"required"`
	After     string   `json:"after" api:"null,max=40"`
	Listening *bool    `json:"listening" api:"nonnull,default=true"`
	State     string   `json:"state" api:"enum=alive_idle|alive_busy,default=alive_idle"`
	Blocked   *string  `json:"blocked" api:"max=200"`
}

type actionResultBody struct {
	_      struct{}        `api:"name=ResultIn"`
	State  string          `json:"state" api:"hidden"`
	Status string          `json:"status" api:"required,pattern=^(done|rejected|failed|unsupported)$"`
	Result json.RawMessage `json:"result" api:"hidden"`
	Data   json.RawMessage `json:"data" api:"type=@freeObject"`
	Error  string          `json:"error" api:"hidden"`
	Detail string          `json:"detail" api:"null,max=2000"`
}

type rotationBody struct {
	Force bool `json:"force"`
}

type permissionRequestBody struct {
	_              struct{}        `api:"name=PermissionRequestIn"`
	SessionID      int64           `json:"session_id" api:"required"`
	RequestID      string          `json:"request_id" api:"required,max=64"`
	Type           string          `json:"type" api:"null,enum=tool|sandbox|other"`
	Tool           string          `json:"tool" api:"required,max=200"`
	Input          json.RawMessage `json:"input" api:"required,type=string,max=65536"`
	InputTruncated bool            `json:"input_truncated" api:"default=false"`
	InputSHA256    string          `json:"input_sha256" api:"required,max=64"`
	Options        []string        `json:"options" api:"required,max=2"`
	Since          string          `json:"since" api:"required,max=40"`
	ExpiresOn      string          `json:"expires_on" api:"required,max=40"`
}

type permissionAnswerBody struct {
	_           struct{} `api:"name=AnswerIn"`
	Decision    string   `json:"decision" api:"required,enum=allow|deny"`
	Reason      string   `json:"reason" api:"null,max=2000"`
	InputSHA256 string   `json:"input_sha256" api:"required,max=64"`
}

type outOfCreditBody struct {
	_         struct{} `api:"name=CreditEpuiseIn,open"`
	Provider  string   `json:"provider" api:"required,max=40,min=1"`
	Tool      string   `json:"tool" api:"hidden"`
	Scope     string   `json:"scope" api:"null,max=40"`
	Window    string   `json:"window" api:"max=30,min=1,default=5h"`
	SessionID *int64   `json:"session_id" api:"min=1.0"`
	ResetsAt  string   `json:"resets_at" api:"hidden"`
	ResumesAt string   `json:"resumes_at" api:"null,max=40"`
	Detail    string   `json:"detail" api:"null,max=200"`
}

type turnFailureBody struct {
	_          struct{} `api:"name=TurnFailureIn,open"`
	SessionKey string   `json:"session_key" api:"required,min=1"`
	Cause      string   `json:"cause"`
	Kind       string   `json:"kind" api:"hidden"`
	SignIn     bool     `json:"sign_in" api:"default=false"`
	FirstTurn  bool     `json:"first_turn" api:"default=false"`
	GaveUp     bool     `json:"gave_up" api:"default=false"`

	CredentialFingerprint string `json:"credential_fingerprint"`
}

type turnSuccessBody struct {
	_          struct{} `api:"name=TurnSuccessIn,open"`
	SessionKey string   `json:"session_key"`

	CredentialFingerprint string `json:"credential_fingerprint"`
}

type startReconnectBody struct {
	MachineID int64  `json:"machine_id"`
	ID        string `json:"id"`
	Tool      string `json:"tool"`
}

type hiddenNewerModelBody struct {
	Tool     string `json:"tool"`
	Provider string `json:"provider"`
	Rank     int    `json:"rank"`
	Model    string `json:"model"`
}

type levelChoicesBody struct {
	_ struct{} `api:"inline"`
	// One item per (tool, provider, level) to set.
	Choices []struct {
		Tool string `json:"tool" api:"required"`
		// The subscription's provider; "" applies to every provider of the tool.
		Provider string `json:"provider"`
		// One independent quota of the provider; absent or "" covers the whole provider and drops its per-quota choices of the level (#2740).
		QuotaKey string `json:"quota_key" api:"max=40"`
		Rank     int    `json:"rank" api:"required,enum=10|20|30|40|50"`
		// An id chooses that model for the level, "" means "no model at this level", null restores Odea's default.
		ModelID *string `json:"model_id" api:"required"`
	} `json:"choices"`
}

type terminationRequestBody struct {
	_      struct{} `api:"name=SessionTerminationRequestBody"`
	Reason string   `json:"reason" api:"required,max=500,min=1"`
}
