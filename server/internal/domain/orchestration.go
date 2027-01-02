package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	ActionStateRequested  = "requested"
	ActionStateRejected   = "rejected"
	ActionStateInProgress = "in_progress"
	ActionStateDone       = "done"
	ActionStateFailed     = "failed"
	ActionStateCancelled  = "cancelled"
)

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

const (
	HandoffStateNote       = "handoff_note"
	HandoffStateLaunch     = "launch"
	HandoffStateHibernated = "hibernated"
	HandoffStateDone       = "done"
	HandoffStateAbandoned  = "abandoned"
)

const (
	HandoffTriggerManual    = "manual"
	HandoffTriggerAuto      = "auto"
	HandoffTriggerHibernate = "hibernate"
)

type ToolAccount struct {
	ID                    int64
	OwnerUserID           int64
	Provider              string
	Label                 string
	Type                  string
	Capabilities          []byte
	Key                   string
	ManualOnly            bool
	Suspended             bool
	Resumed               bool
	SwitchesSessionsSince *time.Time
	ZDR                   ZDRMark
	Supervised            bool
	BillingTier           BillingTier
	BillingTierOverride   BillingTier
	BillingTierOverrideAt *time.Time
	PreferredTool         string
	PromptCacheTTL        CacheWriteTTL
	UnusedCredit          UnusedCredit
	CreditPerMonthUSD     float64
	CreditRenewsOn        string
	AtZero                AtZero
	AccessMode            AccessMode
	CredentialCustody     CredentialCustody
	CredentialState       CredentialState
	AutoPick              bool
	RemainderUnreadable   bool
	Allowances            []SubscriptionAllowance
	EndedAt               *time.Time
	EndedBy               string
	CreatedAt             time.Time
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
	VersionMajor     string
	UntestedMajor    bool
	MajorConfirmedBy string
	MajorConfirmedAt *time.Time
	InstalledMajors  []InstalledToolMajor
	SelectedMajor    string
	SelectedMajorBy  string
	SelectedMajorAt  *time.Time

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
	// The refusal may belong to another account, so it leaves no line in this account's quota history.
	// It is never read back.
	Unattributed bool
}

// Released connectors still say "jour", "semaine" or "mois": this is the one place that reads them.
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
	ReplacesSessionID    *int64
	AgreementID          *int64
	StructureOrigin      *StructureOrigin
	OriginAudience       CrewAudience
	RequestedAt          time.Time
	FinishedAt           *time.Time
}

func (action Action) WithOriginFor(actor Actor) Action {
	if action.StructureOrigin != nil && !action.OriginAudience.Includes(actor) {
		action.StructureOrigin = nil
	}
	return action
}

type Handoff struct {
	WaitsForLevels     bool
	WaitCause          HandoffWaitCause
	WaitingSince       *time.Time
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
	NoteSignalBCID     *int64
	NoteSignalAckedAt  *time.Time
	NoteRemindedAt     *time.Time
	WakeWaitCause      WakeWaitCause
	WakeWaitingSince   *time.Time
	WakeThreadID       *int64
}

type HandoffTransferredThread struct {
	ThreadID  int64
	MessageID int64
}

type AutoHandoffGuard struct {
	SessionEnded        bool
	LaunchedByAgora     bool
	HasActiveHandoff    bool
	AlreadyRelayed      bool
	Replaced            bool
	HasPendingTerminate bool
	AbandonedCount      int
	LastAbandonedAt     *time.Time
	OwnerUserID         int64
	LastOwnerAutoAt     *time.Time
}

type QuotaAccount struct {
	Provider string
	Quotas   map[string]float64
	Resets   map[string]*time.Time
	Starts   map[string]*time.Time
	Now      time.Time
	Scopes   map[string]QuotaAccount
}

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
	ID            string
	Rank          int
	UpToRank      int
	Account       string
	ToolAccountID int64
	Capabilities  map[string]bool
	Tool          string
	GridTool      string
	Scopes        []string
	Effort        string
	SettingsID    string
	// Not computed (0): ServesRank falls back to Rank/UpToRank.
	// Computed but empty: the model serves nothing, yet Rank keeps the catalog rank, which the max guardrail reads.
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
	BillsAtZero      map[string]bool
	LocalUnavailable map[string]string
	QuotaPaused      map[string]bool
	Unreadable       map[string]bool
	RankTolerance    int
}

type ArbitrationChoice struct {
	Model       AvailableModel
	Filling     *float64
	Pace        *float64
	Unavailable string
	Saturated   bool
	// Kept apart from Unavailable so that launches that only continue on a saturated model are not marked as unavailable.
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

// Never returns an empty string or one starting with '-'.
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

// A bare "/" root matches nothing.
func PathUnderRoot(targetPath, root string) bool {
	t := cleanRepoPathKey(targetPath)
	r := cleanRepoPathKey(root)
	if t == "" || r == "" {
		return false
	}
	return UnderRootPath(t, r)
}
