package domain

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type InventoryChoice struct {
	ID        int64
	MachineID int64
	Kind      string
	Key       string
	State     string
	DecidedAt time.Time
	DecidedBy string
}

type SessionMetricRecord struct {
	SessionID             int64
	ContextUsed           *int
	ContextMax            *int
	ContextMaxSource      *string
	ContextMaxReliability *string
	ContextMaxNote        *string
	TokensInput           *int64
	TokensOutput          *int64
	TokensCacheRead       *int64
	TokensCacheWrite      *int64
	TokensCacheWrite5m    *int64
	TokensCacheWrite1h    *int64
	TokensPrompt          *int64
	TokensPromptPerCall   *int64
	TokensRequestCount    *int
	TokensAt              *time.Time
	Nature                string
	MetricState           string
	MetricReason          string
	MeasuredAt            *time.Time
	MeasuredFor           *time.Time
	Model                 string
	Reasoning             string
	Capabilities          []byte
	InTurn                *bool
	InstallationID        *int64
	ToolAccountID         *int64
}

// CacheWrite, CacheWrite5m, CacheWrite1h, PromptTokens, PromptTokensPerCall and Requests
// are nil when the tool does not report them, which is not the same as zero.
type SessionTokenBaseline struct {
	Input               int64
	Output              int64
	CacheRead           int64
	CacheWrite          *int64
	CacheWrite5m        *int64
	CacheWrite1h        *int64
	PromptTokens        *int64
	PromptTokensPerCall *int64
	Requests            *int
}

// CacheWriteTokens, CacheWrite5mTokens, CacheWrite1hTokens, PromptTokens, PromptTokensPerCall and Requests
// are nil when unreported, which is not the same as zero.
type ActivityMinuteRecord struct {
	SessionID           int64
	Minute              time.Time
	WorkingSeconds      int
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheWriteTokens    *int64
	CacheWrite5mTokens  *int64
	CacheWrite1hTokens  *int64
	PromptTokens        *int64
	PromptTokensPerCall *int64
	Requests            *int
	Reasoning           string
}

type ServedWelcome struct {
	SessionID     int64
	Tool          string
	Source        string
	Body          string
	Characters    int
	Bytes         int
	MaxCharacters int
	MaxBytes      int
	IsShort       bool
	ServedAt      time.Time
}

type ToolConnection struct {
	MachineID int64
	Tool      string
	State     string
	Since     *time.Time
	ExpiresOn *time.Time
	Reconnect bool
	Reason    string
	Source    string
	Pending   *int
	UpdatedAt time.Time
}

type PermissionRequest struct {
	ID             int64
	RequestID      string
	MachineID      int64
	SessionID      int64
	Kind           string
	Tool           string
	Input          []byte
	InputTruncated bool
	InputSHA256    string
	Options        []byte
	State          string
	Decision       string
	Reason         string
	DecidedBy      string
	Since          time.Time
	ExpiresOn      time.Time
	DecidedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ReconnectStream struct {
	ID           string
	MachineID    int64
	OwnerUserID  int64
	Tool         string
	Step         string
	URL          string
	UserCode     string
	AwaitingCode bool
	Code         string
	Message      string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	FinishedAt   *time.Time
}

type TurnWait struct {
	LineID      int64
	SessionID   int64
	ThreadID    int64
	MessageIDs  []int64
	Since       time.Time
	DeliveredAt *time.Time
	CreatedAt   time.Time
}

type SessionDeliverer struct {
	SessionID   int64
	MachineID   int64
	Deliverer   string
	ClaimedAt   time.Time
	HeartbeatAt time.Time
}

type DeliverySessionState struct {
	SessionID    int64
	AgentID      int64
	MachineID    int64
	OwnerUserID  int64
	Code         string
	WakeMode     WakeMode
	Deliverer    string
	HeldAt       *time.Time
	Suspended    bool
	CreditPaused bool
	Terminating  bool
	// The session answers again at that time, whether or not the sweeper has run.
	CreditPausedUntil     *time.Time
	EndedAt               *time.Time
	HandedOver            bool
	InboxMsgCursor        int64
	InboxBCCursor         int64
	DeliveryBlocked       string
	DeliveryBlockedAuthor string
	TurnFailureKind       string
}

// A held session receiving nothing is not a delivery fault (#1039).
func (s DeliverySessionState) DeliveryHeld() bool {
	return s.HeldAt != nil || s.Suspended || s.CreditPaused || s.Terminating
}

func (s DeliverySessionState) ManualHandoffNoNoteCause(now time.Time) UnavailableCause {
	if s.Suspended {
		return UnavailableCauseSuspended
	}
	if s.CreditPaused && (s.CreditPausedUntil == nil || s.CreditPausedUntil.After(now)) {
		return UnavailableCauseExhausted
	}
	if strings.TrimSpace(s.DeliveryBlocked) == "turn" ||
		(s.DeliveryBlockedAuthor == "turn" && s.TurnFailureKind == string(apiv3.TurnFailureQuota)) {
		return UnavailableCauseTurnCut
	}
	return ""
}

type DeliveryItem struct {
	Kind                   string
	Cursor                 string
	MessageID              int64
	BreadcrumbID           int64
	ThreadID               int64
	ThreadSubject          string
	MessageKind            string
	Content                string
	CreatedAt              time.Time
	AuthorAgentID          int64
	AuthorHandle           string
	AuthorName             string
	AuthorPublicName       string
	AuthorPublicNameSource string
	AuthorOwnerName        string
	AuthorType             string
	AuthorRepo             string
	AuthorRole             string
	AuthorCode             string
	AuthorOwnerUserID      int64
	AuthorExternal         bool
	IsRequest              bool
	RequestForMe           bool
	RequestTargets         []string
	ReplyTo                int64
	ReplyFile              *ReplyFile
	AnsweredRequest        bool
	AnswerProgress         *apiv3.DeliveryAnswerProgress
	CarriesAnswer          bool
	BreadcrumbKind         string
	Quiet                  bool

	Files []MessageFile

	// The application layer consumes it and it is never serialized.
	Secret *DeliverySecret
}

type AuditLogEntry struct {
	At               time.Time
	ActorKind        string
	ActorUserID      *int64
	ActorAgentID     *int64
	ActorSessionID   *int64
	OnBehalfOfUserID *int64
	Action           string
	ObjectType       string
	ObjectID         *int64
	Details          []byte
}

const (
	RotationRevokedBy     = "rotation"
	RotationReasonPrefix  = "rotation:"
	RotationAbandonedBy   = "rotation-abandonnee"
	MaxReconnectURLLength = 4096
)

func RotationReason(successorID int64) string {
	return fmt.Sprintf("%s%d", RotationReasonPrefix, successorID)
}

func ParseRotationSuccessorID(revokedBy, revokedReason string) (int64, bool) {
	if revokedBy != RotationRevokedBy || !strings.HasPrefix(revokedReason, RotationReasonPrefix) {
		return 0, false
	}
	rawID := strings.TrimPrefix(revokedReason, RotationReasonPrefix)
	if rawID == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func IsReconnectableTool(tool string) bool {
	return len(ActiveModelCatalog().AllowedReconnectHosts(tool)) > 0
}

func AllowedReconnectURL(tool, rawURL string) bool {
	if rawURL == "" || len(rawURL) > MaxReconnectURLLength || !strings.HasPrefix(rawURL, "https://") {
		return false
	}
	hosts := ActiveModelCatalog().AllowedReconnectHosts(tool)
	if len(hosts) == 0 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	for _, allowed := range hosts {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return true
		}
	}
	return false
}

const MaxReconnectCodeLength = 512

func ValidateReconnectCode(raw string) (string, bool) {
	c := strings.TrimSpace(raw)
	if len(c) == 0 || len(c) > MaxReconnectCodeLength {
		return "", false
	}
	for i := 0; i < len(c); i++ {
		if c[i] < 0x21 || c[i] > 0x7e {
			return "", false
		}
	}
	return c, true
}

type ToolOutage struct {
	MachineID int64
	Machine   string
	Tool      string
	Since     *time.Time
	Text      string
}

func ToolDisplayName(tool string) string {
	return ActiveModelCatalog().ToolDisplayName(tool)
}

func FormatToolOutageText(tool, machine string, since *time.Time, now time.Time) string {
	host := strings.TrimSpace(machine)
	if host == "" {
		host = "its host"
	}
	base := fmt.Sprintf("%s disconnected on %s", ToolDisplayName(tool), host)
	if since == nil || since.IsZero() {
		return base
	}
	s := since.UTC()
	hm := fmt.Sprintf("%02dh%02d", s.Hour(), s.Minute())
	if now.UTC().Sub(s) > 20*time.Hour {
		return fmt.Sprintf("%s since on %02d/%02d at %s", base, s.Day(), int(s.Month()), hm)
	}
	return fmt.Sprintf("%s since %s", base, hm)
}

func MaskCrossOwnerDeliveryItem(it DeliveryItem, viewerOwnerUserID int64) DeliveryItem {
	if viewerOwnerUserID <= 0 || it.AuthorOwnerUserID <= 0 || it.AuthorOwnerUserID == viewerOwnerUserID {
		return it
	}
	it.AuthorHandle = ""
	it.AuthorRepo = ""
	it.AuthorCode = ""
	it.AuthorExternal = true
	if !IsHumanAgentType(it.AuthorType) && !IsGuestAgentType(it.AuthorType) {
		if pub := strings.TrimSpace(it.AuthorPublicName); pub != "" {
			it.AuthorName = pub
		} else {
			resolved := ResolvePublicAgentName(PublicAgentNameInput{
				OwnerDisplayName: it.AuthorOwnerName,
				AgentType:        it.AuthorType,
			})
			it.AuthorName = resolved.Name
			it.AuthorPublicName = resolved.Name
			it.AuthorPublicNameSource = resolved.Source
		}
	}
	return it
}

func FormatDeliveryRequestTarget(
	name, machine, agentType, sessionCode, ownerDisplayName, publicName string,
	external bool,
) string {
	if external && !IsHumanAgentType(agentType) && !IsGuestAgentType(agentType) {
		if pub := strings.TrimSpace(publicName); pub != "" {
			return pub
		}
		return ResolvePublicAgentName(PublicAgentNameInput{
			OwnerDisplayName: ownerDisplayName,
			AgentType:        agentType,
		}).Name
	}
	handle := FormatAgentHandle(name, machine, IsHumanAgentType(agentType))
	if handle == "" {
		handle = strings.TrimSpace(name)
	}
	if sessionCode != "" {
		handle += "#" + sessionCode
	}
	return handle
}

type UserAutoSuccessorConfig struct {
	Enabled   bool
	Threshold int
}

type SessionRepositoryInfo struct {
	SessionID      int64
	MachineID      int64
	OwnerUserID    int64
	EndedAt        *time.Time
	EndPromptAt    *time.Time
	Repo           string
	RepoRoot       string
	RepositoryID   *int64
	RepositoryName string
}

type AnnouncementTake struct {
	ID          int64
	MessageID   int64
	ThreadID    int64
	TeamID      int64
	TeamName    string
	AgentID     int64
	SessionID   *int64
	AgentHandle string
	TakenAt     time.Time
	ReleasedAt  *time.Time

	LiaisonThreadID *int64
}
