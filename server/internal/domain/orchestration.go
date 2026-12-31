package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Orchestration domain: accounts, installations, quotas, actions, handoffs, arbiter, spawn naming.

// ActionState enumerates durable connector action lifecycle states.
const (
	ActionStateRequested  = "requested"
	ActionStateRejected   = "rejected"
	ActionStateInProgress = "in_progress"
	ActionStateDone       = "done"
	ActionStateFailed     = "failed"
	ActionStateCancelled  = "cancelled"
)

// Canonical connector action type identifiers matching the connector capability vocabulary.
const (
	ActionTypeSessionSpawn      = apiv3.ActionSessionSpawn
	ActionTypeSessionTerminate  = apiv3.ActionSessionTerminate
	ActionTypeSessionEffortSet  = apiv3.ActionSessionEffortSet
	ActionTypeHostFSBrowse      = apiv3.ActionHostFSBrowse
	ActionTypeSessionCompact    = "odea/session.compact"
	ActionTypeSessionPermission = "odea/session.permission"
)

func IsTerminateActionType(t string) bool {
	return t == ActionTypeSessionTerminate
}

// HandoffState enumerates durable handoff lifecycle states.
const (
	HandoffStateNote       = "handoff_note"
	HandoffStateLaunch     = "launch"
	HandoffStateHibernated = "hibernated"
	HandoffStateDone       = "done"
	HandoffStateAbandoned  = "abandoned"
)

// HandoffTrigger enumerates durable handoff trigger kinds.
const (
	HandoffTriggerManual    = "manual"
	HandoffTriggerAuto      = "auto"
	HandoffTriggerHibernate = "hibernate"
)

type ToolAccount struct {
	ID           int64
	OwnerUserID  int64
	Provider     string
	Label        string
	Type         string
	Capabilities []byte
	Key          string
	ManualOnly   bool
	// Suspended is the human's own mark on the account (#121); Resumed is its opposite.
	Suspended bool
	Resumed   bool
	// SwitchesSessionsSince dates a suspension that switches open sessions to
	// another subscription (#176); nil when the account is not suspended, or was
	// before that rule.
	SwitchesSessionsSince *time.Time
	// ZDR and Supervised are the owner's marks on the account (data_marks.go).
	ZDR        ZDRMark
	Supervised bool
	// BillingTier is the connector-detected cost family (local, free, paid); "" defaults to paid.
	BillingTier BillingTier
	// BillingTierOverride is the optional operator override (free, paid); "" means Auto.
	BillingTierOverride BillingTier
	// BillingTierOverrideAt records when BillingTierOverride was last updated by an operator.
	BillingTierOverrideAt *time.Time
	// PreferredTool is the optional tool assigned to this account by the operator.
	PreferredTool     string
	PromptCacheTTL    CacheWriteTTL
	UnusedCredit      UnusedCredit
	AtZero            AtZero
	AccessMode        AccessMode
	CredentialCustody CredentialCustody
	CredentialState   CredentialState
	// AutoPick enables automatic selection of an unmeasured free-tier account.
	AutoPick            bool
	RemainderUnreadable bool
	Allowances          []SubscriptionAllowance
	EndedAt             *time.Time
	EndedBy             string
	CreatedAt           time.Time
}

type Installation struct {
	ID               int64
	MachineID        int64
	MachineName      string
	Tool             string
	Version          string
	ToolAccountID    *int64
	Accounts         []InstallationAccount
	Capabilities     []byte
	LaunchConsent    *apiv3.LaunchConsent
	ParallelAccounts *bool
	MeasuredAt       *time.Time
	TestedMinVersion string
	TestedMaxVersion string
	CompatStatus     string

	AvailableVersion   string
	AvailableCheckedAt *time.Time
}

type QuotaWindow struct {
	ID            int64
	ToolAccountID int64
	Scope         string
	WindowName    string
	Utilization   *float64
	ResetsAt      *time.Time
	StartsAt      *time.Time
	MeasuredAt    time.Time
	Source        string
	Reliability   string
	Used          *float64
	Limit         *float64
	Machine       string
	// Unattributed: the write concerns a refusal that may be another account's (see
	// PossibleRefusalAccounts), so it leaves no line in the account's quota history.
	// It is never read back.
	Unattributed bool
}

// ConnectorQuotaWindow is the name a quota window sent by a connector is kept
// under. Released connectors still say "jour", "semaine" or "mois": this is the
// one place that reads them. A window the server does not know passes as sent.
func ConnectorQuotaWindow(window string) string {
	trimmed := strings.TrimSpace(window)
	switch strings.ToLower(trimmed) {
	case "semaine":
		return "week"
	case "jour":
		return "day"
	case "mois":
		return "month"
	default:
		return trimmed
	}
}

type Action struct {
	ID                   int64
	Type                 string
	TargetSessionID      *int64
	TargetInstallationID *int64
	TargetToolAccountID  *int64
	RequesterKind        RequesterKind
	RequesterAgentID     *int64
	RequesterSessionID   *int64
	RequesterHandle      string
	OriginThreadID       *int64
	ParentActionID       *int64
	Depth                int
	State                string
	Parameters           []byte
	Result               []byte
	ResultSessionID      *int64
	RequestedAt          time.Time
	FinishedAt           *time.Time
}

type Handoff struct {
	ID                 int64
	SessionID          int64
	AgentID            int64
	State              string
	RequesterKind      RequesterKind
	RequesterAgentID   *int64
	RequesterSessionID *int64
	RequesterHandle    string
	RequesterName      string
	OwnerUserID        *int64
	Parameters         []byte
	CreditSwitch       bool
	HandoffNote        string
	ActionID           *int64
	SuccessorSessionID *int64
	EndMode            string
	EndActionID        *int64
	Reason             string
	RequestedAt        time.Time
	DueAt              *time.Time
	DepositedAt        *time.Time
	DoneAt             *time.Time
	AbandonedAt        *time.Time
	SeenAt             *time.Time
	TriggerKind        string
	TriggerContext     *int
	TriggerThreshold   *int
	WaitEndsAt         *time.Time
	// Handoff-note reminder tracking (#858): the initial signal breadcrumb
	// that asked for the note, when the connector cursor acknowledged it, and
	// when the single dedicated reminder was claimed.
	NoteSignalBCID    *int64
	NoteSignalAckedAt *time.Time
	NoteRemindedAt    *time.Time
}

type HandoffTransferredThread struct {
	ThreadID  int64
	MessageID int64
}

// AutoHandoffGuard captures durable database state checked before triggering an
// automatic context-threshold handoff.
type AutoHandoffGuard struct {
	SessionEnded        bool
	LaunchedByAgora     bool
	HasActiveHandoff    bool
	AlreadyRelayed      bool
	HasPendingTerminate bool
	AbandonedCount      int
	LastAbandonedAt     *time.Time
	// OwnerUserID is the owner of the session's machine: the pace of automatic
	// handoffs is counted per owner.
	OwnerUserID int64
	// LastOwnerAutoAt is the request time of the owner's latest automatic handoff.
	LastOwnerAutoAt *time.Time
}

type QuotaAccount struct {
	Provider string
	Quotas   map[string]float64
	Resets   map[string]*time.Time
	Starts   map[string]*time.Time
	Now      time.Time
	Scopes   map[string]QuotaAccount
}

// ArbitrationSession holds the open-session state used to count the sessions at work on
// each subscription.
type ArbitrationSession struct {
	SessionID        int64
	Adapter          string
	AgentType        string
	Model            string
	MachineID        int64
	ToolAccountID    *int64
	StartedAt        time.Time
	LastOwnMessageAt *time.Time
}

type AvailableModel struct {
	ID string
	// Rank is the base cognitive tier rank the model serves.
	Rank int
	// UpToRank is the optional upper cognitive tier rank the model also serves
	// (strictly greater than Rank and strictly less than MaxRank); 0 means single-tier.
	UpToRank      int
	Account       string
	ToolAccountID int64
	Capabilities  map[string]bool
	Tool          string
	GridTool      string
	Scopes        []string
	// Effort is the reasoning effort the model is started with to serve Rank;
	// "" leaves the tool's default.
	Effort string
	// SettingsID names the entry in the level settings when one model serves
	// several levels by effort (see LevelID); "" when ID is enough.
	SettingsID string
	// LevelsServed is the set of ranks the model serves after the owner's
	// per-level choices (ApplyLevelChoices, #838): the catalog range plus the
	// chosen levels, minus the levels taken by another chosen model or emptied
	// ("no model"). Not computed (0) — ServesRank then falls back to
	// Rank/UpToRank; computed-but-empty — the model serves nothing, and Rank
	// still carries the catalog rank (the max guardrail reads it).
	LevelsServed LevelsServed
	ChosenLevels LevelsServed
}

func SubscriptionKey(accountID int64, provider string) string {
	if accountID > 0 {
		return "account:" + strconv.FormatInt(accountID, 10)
	}
	return canonicalProvider(provider)
}

func (m AvailableModel) DecisionKey() string {
	return SubscriptionKey(m.ToolAccountID, m.Account)
}

// ServesRank reports whether m serves the requested cognitive tier rank: from
// LevelsServed when the owner's level choices were applied (#838), else natively
// at its base level (including sub-level notches) or within its up_to range
// (which never reaches MaxRank).
func (m AvailableModel) ServesRank(rank int) bool {
	if m.LevelsServed.Computed() {
		return m.LevelsServed.Has(rank)
	}
	if m.Rank <= 0 || rank <= 0 {
		return false
	}
	base := LevelOfRank(m.Rank)
	if base == 0 {
		return false
	}
	if base == rank {
		return true
	}
	return m.UpToRank > base && m.UpToRank < MaxRank && rank > base && rank <= m.UpToRank
}

type Arbiter struct {
	// Decision maps below are keyed by SubscriptionKey (#2323).
	ManualOnly       map[string]bool
	Suspended        map[string]bool
	UnusableKey      map[string]bool
	Unknown          map[string]bool
	Supervised       map[string]bool
	ZDROnly          bool
	ZDRAllowed       map[string]bool
	PreferredTools   map[string]string
	LastLaunch       map[string]time.Time
	AccountTiers     map[string]BillingTier
	PaidPerUse       map[string]bool
	CreditLost       map[string]bool
	BillsAtZero      map[string]bool
	LocalUnavailable map[string]string
	QuotaPaused      map[string]bool
	Unreadable       map[string]bool
	RankTolerance    int
}

// ArbitrationChoice is the selected candidate, with its subscription's filling and pace
// (nil without a reading).
type ArbitrationChoice struct {
	Model   AvailableModel
	Filling *float64
	Pace    *float64
	// Unavailable says why no model of the requested level was taken, when
	// Model is a fallback (or saturated).
	Unavailable string
	// Saturated is true when every eligible subscription on the board was
	// saturated and Model was chosen as the least-bad saturated candidate.
	Saturated bool
	// SaturatedReason says why the level has nothing but saturated models. It is
	// set only with Saturated, and kept apart from Unavailable so that launches
	// that only continue on a saturated model are not marked as unavailable.
	SaturatedReason string
}

func NewDefaultArbiter() Arbiter {
	return Arbiter{
		ManualOnly:       map[string]bool{},
		Suspended:        map[string]bool{},
		Unknown:          map[string]bool{},
		ZDRAllowed:       map[string]bool{},
		PreferredTools:   map[string]string{},
		LastLaunch:       map[string]time.Time{},
		AccountTiers:     map[string]BillingTier{},
		LocalUnavailable: map[string]string{},
		QuotaPaused:      map[string]bool{},
	}
}

var reSessionNameSlug = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// FormatSpawnSessionName builds the slugified tool session name
// ("agora-<action_id>-<short-role>", without spaces).
func FormatSpawnSessionName(role string, actionID int64) string {
	slug := strings.ToLower(strings.Trim(reSessionNameSlug.ReplaceAllString(role, "-"), "-"))
	if len(slug) > 30 {
		slug = strings.TrimRight(slug[:30], "-")
	}
	if actionID <= 0 {
		if slug != "" {
			return "odea-" + slug
		}
		return "odea"
	}
	if slug != "" {
		return fmt.Sprintf("odea-%d-%s", actionID, slug)
	}
	return fmt.Sprintf("odea-%d", actionID)
}

// FormatSpawnInstruction wraps a spawn brief with requester and origin thread
// context. Never returns an empty string or a string starting with '-'.
func FormatSpawnInstruction(threadID int64, subject, requester, brief string, briefMsgID int64) string {
	req := strings.TrimSpace(requester)
	if req == "" {
		req = "Odea"
	}
	b := strings.TrimSpace(brief)
	subj := strings.TrimSpace(subject)
	if threadID <= 0 {
		if b != "" {
			return fmt.Sprintf("Brief from %s:\n\n%s", req, b)
		}
		return fmt.Sprintf("Spawned by %s, without a brief or source thread.", req)
	}
	if b == "" {
		return fmt.Sprintf("Spawned by %s from thread %q (#%d), without a brief: read the thread (`odea read %d`) and follow its instructions.", req, subj, threadID, threadID)
	}
	ref := ""
	if briefMsgID > 0 {
		ref = fmt.Sprintf(" (msg %d)", briefMsgID)
	}
	return fmt.Sprintf("Brief from %s, thread %q (#%d)%s:\n\n%s", req, subj, threadID, ref, b)
}

func cleanRepoPathKey(raw string) string {
	p := RepoPathKey(raw)
	if p == "/" {
		return ""
	}
	return p
}

// PathUnderRoot reports whether targetPath equals root or is a descendant of root
// by path components, compared through RepoPathKey. A bare "/" root matches nothing.
func PathUnderRoot(targetPath, root string) bool {
	t := cleanRepoPathKey(targetPath)
	r := cleanRepoPathKey(root)
	if t == "" || r == "" {
		return false
	}
	return UnderRootPath(t, r)
}
