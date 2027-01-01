package contract

import (
	"time"

	"odea/shared/apiv3"
)

type Tool interface {
	Name() string
	ShortName() string
	Label() string
	DetectInstallation() (*Installation, error)
	LocalSession(ref SessionRef) (*LocalSession, *No)
	Version(s *LocalSession) string
}

type Delivers interface {
	OpenDelivery(s *LocalSession, sig Signal) (Delivery, error)
	DeliverCondition(s *LocalSession) string
}

type ReadsContext interface {
	ReadContext(s *LocalSession) (*Context, error)
	ReadContextCondition(s *LocalSession) string
}

type ReadsModel interface {
	ReadModel(s *LocalSession) (string, error)
	ReadModelCondition(s *LocalSession) string
}

type ReadsReasoning interface {
	ReadReasoning(s *LocalSession) string
}

// The effect shows at the next turn: the measurement only moves at the rendered turn.
// At an installation's declaration it receives nil: no session is known yet.
type SetsReasoning interface {
	SetReasoning(s *LocalSession, level string) error
	SetReasoningCondition(s *LocalSession) string
}

type ReadsTurnState interface {
	ReadTurnState(s *LocalSession) (inTurn bool, known bool, err error)
	ReadTurnStateCondition(s *LocalSession) string
}

const (
	ActivityWorking = "working"
	ActivityWaiting = "waiting"
	ActivityIdle    = "idle"
	ActivityUnknown = "unknown"
)

// MaxActivityDetail: the bound of the detail, the same as the server route.
const MaxActivityDetail = 40

// MaxPermissionDescription: the bound of the description of a pending
// permission, the same as the server.
const MaxPermissionDescription = 500

// Detail is a short word, never conversation content.
// PermissionDescription is conversation content, sent only for the owner's "For You" card.
type Activity struct {
	State                 string
	Detail                string
	Background            bool
	Since                 string
	PermissionTool        string
	PermissionDescription string
}

// ReadsActivity: odea/session.activity.read. `connu` false: the tool cannot
// say it now (the connector sends "inconnu").
type ReadsActivity interface {
	ReadActivity(s *LocalSession) (a Activity, known bool, err error)
	ReadActivityCondition(s *LocalSession) string
}

// ReportsExhaustedPlan: a tool adapter that directly observes a 429 /
// exhausted plan can warn Odea immediately (`POST /api/v3/connector/out-of-credit`)
// without waiting for the periodic poll.
type ReportsExhaustedPlan interface {
	OnPlanExhausted(fn func(provider, window string, resume time.Time, detail string))
}

// Only counters, never conversation content.
// Cache writes and requests stay absent when the tool does not report them (WithCacheWrite, WithRequests false).
type Tokens struct {
	Input, Output, CacheRead, CacheWrite int64
	Requests                             int64
	WithCacheWrite                       bool
	WithRequests                         bool
	// Cache writes by retention: sent as absent unless the tool reports the split (WithCacheWriteSplit), never a guessed default.
	// Mean prompt tokens per call over the counted Requests: absent unless WithPromptPerCall.
	CacheWrite5m, CacheWrite1h int64
	WithCacheWriteSplit        bool
	PromptTokensPerCall        int64
	WithPromptPerCall          bool
	// Sent as absent, not zero, when the tool does not measure it (WithPromptTotal false).
	PromptTokens    int64
	WithPromptTotal bool
}

type ReadsTokens interface {
	ReadTokens(s *LocalSession) (*Tokens, error)
	ReadTokensCondition(s *LocalSession) string
}

// The connector never decides: without Odea's answer (cut, silent, expired), nothing is returned and the tool's dialog stays.
type AnswersPermission interface {
	// allow applies to this time only; deny carries the reason.
	AnswerPermission(allow bool, pattern string) []byte
	AnswerPermissionCondition(s *LocalSession) string
}

type Compacts interface {
	Compact(s *LocalSession) error
	CompactCondition(s *LocalSession) string
}

type Launches interface {
	Launch(l Launch) (*LaunchedSession, error)
	LaunchCondition(inst *Installation) string
}

type ReadsPermission interface {
	PermissionEffect(permission string) apiv3.PermissionEffect
}

const BypassPermissions = "bypassPermissions"

func UnpromptedOnly(permission string) apiv3.PermissionEffect {
	if permission == BypassPermissions {
		return apiv3.PermissionFollowed
	}
	return apiv3.PermissionIgnored
}

type AsksLaunchConsent interface {
	LaunchConsent(permission string, env map[string]string, folder string) *apiv3.LaunchConsent
	// Recorded on the machine only on its owner's request; a refusal writes nothing.
	GrantLaunchConsent(permission string, env map[string]string) (string, error)
}

type TerminateTarget struct {
	Job            string
	Binary         string
	SessionKey     string
	WithoutSession bool
	// StopLeftovers: nobody takes over from this session, what its finished turns
	// left running is stopped too. False after a handoff: the successor may use it.
	StopLeftovers bool
}

type Terminates interface {
	Terminate(target TerminateTarget) (string, error)
	TerminateCondition(inst *Installation) string
}

const (
	ModeKey = "key"
	ModePID = "pid"
)

// An action for a session the machine did not spawn (parameters.mode "outside_launch"; Odea's README holds the contract).
type EndOutsideLaunch struct {
	By         string
	SessionKey string
	PID        int
	Cwd        string
	SessionID  int64
	Code       string
}

type ReportedEnd struct {
	Key    string
	Detail string
}

// Only called with a mode declared through SubCapabilities on odea/session.terminate.
type TerminatesOutsideLaunch interface {
	TerminateOutsideLaunch(f EndOutsideLaunch) (*ReportedEnd, error)
}

type ListsSessions interface {
	ListSessions() ([]LocalSession, error)
	ListSessionsCondition(inst *Installation) string
}

// Labels of the turns that die with the connector's restart (its control group; cursor-agent on Windows, macOS, and Linux without scope).
// The update waits until none are left. A turn already out of the group is not listed: the restarted connector readopts it.
type TurnsInFlight interface {
	TurnsInFlight() []string
}

type ResumesTurns interface {
	ResumeTurns()
}

// AdapterName: optional, the adapter name sent to Odea in the declaration
// body (`adapter`), if it differs from Name() (ZCode: "zcode-boite"; without
// this capability, Name() serves as the adapter).
type AdapterName interface {
	Adapter() string
}

// The credentials file a provider reads (ZCode: ~/.zcode/v2/credentials.json, read by Z.ai), resolved by the connector.
// Resolved there so internal/providers does not import the adapter, which would pull SQLite in for one constant.
type CredentialsPath interface {
	CredentialsPath() string
}

// Plan quotas seen in session (Codex daemon account/rateLimits/updated), read by the OpenAI provider adapter.
// Resolved by the connector so internal/providers does not import a tool adapter.
type SessionQuotas interface {
	Providers() []string
	ReadSessionQuotas() *Quotas
}

// Read on demand without a session (Grok Build _x.ai/billing), for a provider adapter with no endpoint of its own.
// A Failure says why the figures are unknown.
type PlanQuotas interface {
	Providers() []string
	PlanQuotasCondition() string
	PlanQuotasEnv() []string
	ReadPlanQuotas() (*Quotas, error)
}

type RateLimitsRecorder interface {
	RecordRateLimits(data any, at time.Time)
}

// PID 0 means no pid: Odea refuses a zero pid.
// Shell is formatted by the tool (base name, truncated, no .exe); the caller merges the system fields.
type ToolFields struct {
	PID   int
	Shell string
}

// ZCode adds none: one ZCode process carries several sessions, so its pid does not designate one.
type DeclarationFields interface {
	AddFields(sig Signal) ToolFields
}

// Claude Code: the role of a session served by its daemon comes from the table of spawns, not its environment, which the daemon passes on.
type SignalFix interface {
	FixSignal(sig Signal) Signal
}

type ExtraSource interface {
	ValidSource(source string) bool
}

type ChecksProcess interface {
	IsProcess(argv []string) bool
}

// The odea command forwards only the variables in the grammar hints (connector/grammar/): each one listed here must be there too.
// Claude Code: CLAUDE_CODE_SESSION_ID; ZCode: ZCODE_SESSION_ID; Codex: CODEX_THREAD_ID.
type IdentificationHints interface {
	IdentificationVariables() []string
}
