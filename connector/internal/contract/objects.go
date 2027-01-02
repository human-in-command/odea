package contract

import (
	"encoding/json"
	"time"

	"odea/shared/apiv3"
)

type Installation struct {
	Tool          string
	Binary        string
	Version       string
	SourceVersion string
	Compatibility Compatibility
	Majors        []InstalledMajor
}

// SessionID and PID are always integers, nil for absent: no Avec* flag, since nil already says it.
type SessionRef struct {
	SessionID  *int64
	SessionKey string
	PID        *int
	AgentType  string
}

// Start guards against the reuse of a PID. Empty values stand for None: PID 0, and SessionID 0 with WithSessionID false.
type LocalSession struct {
	Tool          string
	Key           string
	PID           int
	Start         string
	Folder        string
	Version       string
	Socket        string
	Status        string
	SessionID     int64
	WithSessionID bool
}

// Nature: fill (what the model will see at the next turn) or total (a token sum that never goes down; not compared to a window).
// A failed read is carried by State and Reason, told apart from a session with no measurement.
type Context struct {
	Used   int64
	Max    int64
	At     string
	Nature string
	State  string
	Reason string
}

const (
	NatureFill       = "fill"
	NatureCumulative = "cumulative"
	FailureState     = "failed"
)

type Launch struct {
	Folder      string
	Name        string
	Instruction string
	Role        string
	// Empty for a spawn by folder. The table gives it back to the session, which cannot read it in the daemon's environment.
	Repository       string
	Permission       string
	RemoteControl    bool
	Env              map[string]string
	Args             []string
	Binary           string
	ToolVersionMajor string
	Model            string
	// ZCode sets it with the model, its engine requires it; a tool with no such level ignores it.
	Reasoning      string
	Isolation      string
	PromptCacheTTL string
	Thread         int64
	BriefMsg       int64
	Action         int64
	Provider       string
	AccountKey     string
	AccountType    string
	ToolAccountID  int64

	AccessMode        apiv3.AccessMode
	Payer             apiv3.AllowancePayer
	CredentialCustody apiv3.CredentialCustody
	ColdStartMargin   time.Duration
}

// Default is marked only when the tool says so (never guessed). Window is 0 when the tool's source says nothing.
type CatalogModel struct {
	ID      string
	Label   string
	Default bool
	Window  int
}

type LaunchedSession struct {
	Job        string
	Name       string
	Via        string
	SessionKey string
	PID        int
	URL        string
	Approval   string
}

type LocalAccountStatus struct {
	Available      bool
	Status         string
	Warm           *bool
	MaxSlots       *int
	UsedSlots      *int
	AvailableSlots *int
}

// Never a secret value, only a path, variable name, URL or fingerprint; it does not leave the machine. A field not set is empty.
type AccountConf struct {
	IdentityKey          string
	CredentialsPath      string
	ZcodeCredentialsPath string
	ConfigPath           string
	UsageURL             string
	QuotaURL             string
	Plan                 string
	Subscription         string
}

// Conf carries only paths or variable names, never a secret value, and never leaves the machine.
type LocalAccount struct {
	Provider        string
	Label           string
	Type            string
	BillingTier     string
	AccessMode      apiv3.AccessMode
	ConfiguredTools []string
	Conf            AccountConf
	Models          []CatalogModel
	LocalStatus     *LocalAccountStatus
	ColdStartMargin time.Duration
}

type Window struct {
	Scope       string
	Window      string
	Utilization float64
	ResetAt     string
	StartsAt    string
	// The source gives no share used: Utilization then means nothing.
	ShareUnknown bool
	Used         *float64
	Limit        *float64
}

type Quotas struct {
	Windows     []Window
	Plan        string
	Reliability string
	// Reported by the provider as a fact of its own: the plan name says nothing of it.
	FreeTier   bool
	Unmeasured string
}

// The messaging token of a served session is never logged.
// The Avec* fields tell a transmitted field from its zero value: None differs from 0 and false.
type Signal struct {
	Tool                string
	SessionID           int64
	WithSessionID       bool
	Key                 string
	PID                 int
	WithPID             bool
	Socket              string
	Token               string
	Mode                string
	Name                string
	Repository          string
	Cwd                 string
	Remote              string
	RepoRoot            string
	FolderProof         string
	PathCaseInsensitive bool
	Access              string
	Source              string
	Role                string
	Shell               string
	Inbox               bool
	WithInbox           bool
	SignalledAt         float64
	WithSignalledAt     bool
	LiveWatch           bool
	// Action: 0 when unknown. The claude hook shim draws it from the Claude Code job (CLAUDE_JOB_DIR).
	Action     int64
	Job        string
	RateLimits json.RawMessage
}

// Input (the tool's JSON) is cut at 64 KiB (InputTruncated); the fingerprint stays that of the whole input.
type PermissionRequest struct {
	Tool           string
	Key            string
	RequestID      string
	ToolName       string
	Input          string
	InputTruncated bool
	InputSHA256    string
	Options        []string
	Since          string
	ExpiresAt      string
}

type PermissionRequestView struct {
	Tool           string   `json:"tool"`
	Key            string   `json:"key"`
	RequestID      string   `json:"request_id"`
	ToolName       string   `json:"tool_name"`
	Input          string   `json:"input"`
	InputTruncated bool     `json:"input_truncated"`
	InputSHA256    string   `json:"input_sha256"`
	Options        []string `json:"options"`
	Since          string   `json:"since"`
	ExpiresAt      string   `json:"expires_on"`
}

func (d PermissionRequest) View() PermissionRequestView {
	opts := make([]string, len(d.Options))
	copy(opts, d.Options)
	return PermissionRequestView{
		Tool:           d.Tool,
		Key:            d.Key,
		RequestID:      d.RequestID,
		ToolName:       d.ToolName,
		Input:          d.Input,
		InputTruncated: d.InputTruncated,
		InputSHA256:    d.InputSHA256,
		Options:        opts,
		Since:          d.Since,
		ExpiresAt:      d.ExpiresAt,
	}
}

type SignalView struct {
	Tool        string          `json:"tool"`
	Key         string          `json:"key"`
	SessionID   *int64          `json:"session_id,omitempty"`
	PID         *int            `json:"pid,omitempty"`
	Socket      string          `json:"socket,omitempty"`
	Token       string          `json:"token,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	Name        string          `json:"name,omitempty"`
	Repository  string          `json:"repository,omitempty"`
	Cwd         string          `json:"cwd,omitempty"`
	Access      string          `json:"access,omitempty"`
	Source      string          `json:"source,omitempty"`
	Role        string          `json:"role,omitempty"`
	Shell       string          `json:"shell,omitempty"`
	Inbox       *bool           `json:"mailbox,omitempty"`
	SignalledAt *float64        `json:"signalled_at,omitempty"`
	LiveWatch   bool            `json:"live_watch,omitempty"`
	Action      int64           `json:"action,omitempty"`
	Job         string          `json:"job,omitempty"`
	RateLimits  json.RawMessage `json:"rate_limits,omitempty"`
}

func (s Signal) View() SignalView {
	v := SignalView{
		Tool:       s.Tool,
		Key:        s.Key,
		Socket:     s.Socket,
		Token:      s.Token,
		Mode:       s.Mode,
		Name:       s.Name,
		Repository: s.Repository,
		Cwd:        s.Cwd,
		Access:     AccessToWire(s.Access),
		Source:     s.Source,
		Role:       s.Role,
		Shell:      s.Shell,
		LiveWatch:  s.LiveWatch,
		Job:        s.Job,
	}
	if s.WithSessionID {
		id := s.SessionID
		v.SessionID = &id
	}
	if s.WithPID {
		pid := s.PID
		v.PID = &pid
	}
	if s.WithInbox {
		inbox := s.Inbox
		v.Inbox = &inbox
	}
	if s.WithSignalledAt {
		at := s.SignalledAt
		v.SignalledAt = &at
	}
	if s.Action > 0 {
		v.Action = s.Action
	}
	if len(s.RateLimits) > 0 {
		v.RateLimits = s.RateLimits
	}
	return v
}

type DeliveryMessage struct {
	ID     string
	Thread string
}

type Delivery interface {
	Deliver(text string, msg *DeliveryMessage) error
	// endDecided: the end was decided before this pulse (e.g. odea/session.terminate), not observed on the tool's side; only true when alive is false.
	// Reporting that action already detaches the session on the server: the pulse must not detach it a second time (a race).
	Pulse() (bool, string, bool)
	Refresh(sig Signal)
	// One line, without any secret.
	Detail() string
	SessionID() int64
	Close() error
}

type Entered interface{ Entered() []string }

type CurrentTurn interface {
	CurrentTurn() (turn string, since time.Time, ok bool)
}

type BlockableDelivery interface {
	Blockage() string
}

type SignalledAt interface{ SignalledAt() float64 }

// Without it: listening, ack on input and reply footer are true, false, false (the Python defaults).
// AckOnInput waits for the actual entry (Entered), not the drop-off. ZCode is not listening: it is its own watch.
type DeliveryProperties interface {
	Listening() bool
	AckOnInput() bool
	ReplyFooter() bool
}

func Properties(o any) (listening, ackOnInput, replyFooter bool) {
	if p, ok := o.(DeliveryProperties); ok {
		return p.Listening(), p.AckOnInput(), p.ReplyFooter()
	}
	return true, false, false
}
