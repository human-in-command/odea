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

type machineChoicesBody struct {
	_            struct{}          `api:"name=MachineChoiceIn"`
	Tools        map[string]string `json:"tools" api:"items=@machineChoice"`
	Roots        map[string]string `json:"roots" api:"items=@machineChoice"`
	ToolAccounts map[string]string `json:"tool_accounts" api:"items=@machineChoice"`
	Repositories map[string]string `json:"repositories" api:"items=@machineChoice"`
	TrustedRoots map[string]string `json:"trusted_roots" api:"items=@machineChoice"`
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
