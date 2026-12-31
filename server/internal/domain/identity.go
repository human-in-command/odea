package domain

import (
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

// HumanAddressSuffix is the pseudo-machine suffix carried by human addresses
// (<login>@odea). It is reserved and cannot be enrolled as a new machine name.
const HumanAddressSuffix = "odea"

const AgentTypeHuman = "human"

func FormatAgentHandle(name, machine string, humanAddress bool) string {
	if humanAddress {
		return FormatHumanHandle(name)
	}
	if strings.TrimSpace(name) == "" {
		return ""
	}
	if strings.TrimSpace(machine) == "" {
		return name
	}
	return name + "@" + machine
}

func FormatViewedAgentHandle(name, machine string, humanAddress, hidden bool) string {
	if hidden && !humanAddress {
		return name
	}
	return FormatAgentHandle(name, machine, humanAddress)
}

// FormatHumanHandle returns the canonical human address (<name>@odea) for a
// user login or human agent name, or "" when name is blank.
func FormatHumanHandle(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return ""
	}
	return n + "@" + HumanAddressSuffix
}

// IsHumanAddressSuffix reports whether machineName matches the reserved human
// address suffix ("odea", case-insensitive).
func IsHumanAddressSuffix(machineName string) bool {
	return strings.EqualFold(strings.TrimSpace(machineName), HumanAddressSuffix)
}

// RedactedString wraps sensitive credentials so they are never emitted to logs.
type RedactedString string

// MarshalText implements encoding.TextMarshaler, which JSON uses: it writes the
// placeholder.
func (r RedactedString) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

// LogValue implements slog.LogValuer and always returns a redacted placeholder.
func (RedactedString) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

func (RedactedString) String() string {
	return "[REDACTED]"
}

func (r RedactedString) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, r.String()) // best-effort write to the printer
}

type ActorKind = apiv3.ActorKind

const (
	ActorAnonymous = apiv3.ActorAnonymous
	ActorMachine   = apiv3.ActorMachine
	ActorSession   = apiv3.ActorSession
	ActorOperator  = apiv3.ActorOperator
	ActorGateway   = apiv3.ActorGateway
)

type Actor struct {
	Kind ActorKind

	UserID        int64
	UserLogin     string
	PlatformAdmin bool
	AccountKind   AccountKind

	MachineID          int64
	MachineName        string
	MachineIsInterface bool
	// LaunchesElsewhere: the machine's agents may launch on their owner's other machines.
	LaunchesElsewhere bool

	SessionID   int64
	SessionCode string
	AgentID     int64
	AgentName   string
	AgentType   string
	Repo        string

	GatewayID       int64
	GatewayThreadID int64
}

func (a Actor) IsAuthenticated() bool {
	return a.Kind != "" && a.Kind != ActorAnonymous
}

func (a Actor) IsHuman() bool {
	return a.Kind == ActorOperator || IsHumanAgentType(a.AgentType)
}

// CanAdmin reports whether the actor is the platform administrator, signed in to
// the interface. No machine token carries this right.
func (a Actor) CanAdmin() bool {
	return a.Kind == ActorOperator && a.PlatformAdmin
}

func (a Actor) Handle() string {
	switch a.Kind {
	case ActorSession:
		if a.AgentName != "" && a.MachineName != "" {
			return a.AgentName + "@" + a.MachineName
		}
	case ActorOperator:
		return FormatHumanHandle(a.UserLogin)
	case ActorMachine:
		if a.MachineName != "" {
			return a.MachineName
		}
	}
	return ""
}

func ActorAuthorLabel(actor Actor) string {
	if h := actor.Handle(); h != "" {
		return h
	}
	if actor.UserLogin != "" {
		return FormatHumanHandle(actor.UserLogin)
	}
	if actor.MachineName != "" {
		return actor.MachineName
	}
	return "system"
}

// User is a human account on the Odea platform.
type User struct {
	ID            int64
	Login         string
	DisplayName   string
	Email         string
	PlatformAdmin bool
	Kind          AccountKind
	State         string
	CreatedAt     time.Time
}

type Organization struct {
	ID        int64
	Name      string
	State     string
	CreatedAt time.Time
}

type Team struct {
	ID             int64
	OrganizationID int64
	Name           string
	IsDefault      bool
	CreatedAt      time.Time
}

// UISession represents an authenticated human web interface cookie session.
type UISession struct {
	TokenHash  string
	UserID     int64
	ShortCode  bool
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Browser    string
	IP         string
	LastUsedOn *time.Time
}

type Machine struct {
	ID          int64
	OwnerUserID int64
	Name        string
	Kind        string
	IsOperator  bool // a legacy administration entry or an interface entry: never enrollable
	IsInterface bool
	// LaunchesElsewhere: its agents may launch on their owner's other machines. Only the
	// owner sets it, in the interface.
	LaunchesElsewhere bool
	System            []byte
	Capabilities      []byte
	CreatedAt         time.Time
	RetiredAt         *time.Time
	ActiveSession     int
}

type Enrollment struct {
	ID              int64
	OwnerUserID     *int64
	DeviceCodeHash  string
	UserCode        string
	MachineName     string
	Account         string
	Kind            string
	State           string
	RequestedAt     time.Time
	ExpiresAt       time.Time
	RequestedIP     string
	IntervalSeconds int
	LastPollAt      *time.Time
	PollsCount      int
	DecidedAt       *time.Time
	DecidedBy       string
	DecisionNote    string
	ReplaceActive   bool
	DeliveredAt     *time.Time
}

// MachineToken represents a hashed bearer token issued to an enrolled machine.
type MachineToken struct {
	ID            int64
	MachineID     int64
	TokenHash     string
	IssuedAt      time.Time
	IssuedVia     string
	EnrollmentID  *int64
	RevokedAt     *time.Time
	RevokedBy     string
	RevokedReason string
	LastIP        string
	LastUsedAt    *time.Time
	UsesCount     int64
}

type Agent struct {
	ID         int64
	MachineID  int64
	AgentType  string
	Name       string
	Repo       string
	UserID     *int64
	CreatedAt  time.Time
	LastSeenAt time.Time
}

type Session struct {
	ID             int64
	AgentID        int64
	Code           string
	Role           string
	SessionKey     string
	Adapter        string
	WakeMode       WakeMode
	StartedAt      time.Time
	LastSeenAt     time.Time
	EndedAt        *time.Time
	EndReason      apiv3.SessionEndReason
	RelaunchState  string
	PID            *int
	CWD            string
	RepoRemote     string
	RepoRoot       string
	InstallationID *int64
	ToolAccountID  *int64
	Model          string
	// NewsThrough is the last announcement a new session is born with (AgentNews).
	NewsThrough int
	// TaskContract is the optional JSONB ephemeral task worker contract.
	TaskContract []byte
	// SecretHash is the hash of the session's secret; "" when the session is
	// not protected. Never written to JSON, never printed (see SessionSecretHash).
	SecretHash SessionSecretHash `json:"-"`
}

type SessionDetail struct {
	Session
	AgentName   string
	AgentType   string
	Repo        string
	MachineID   int64
	MachineName string
	OwnerUserID int64
	Hibernated  bool
}

func (s SessionDetail) Handle() string {
	return s.AgentName + "@" + s.MachineName
}

func (s SessionDetail) DisplayLabel() string {
	base := fmt.Sprintf("%s#%s", s.Handle(), s.Code)
	if role := strings.TrimSpace(s.Role); role != "" {
		return fmt.Sprintf(`%s "%s"`, base, role)
	}
	return base
}

type SessionFilter struct {
	MachineID   int64
	OwnerUserID int64
	Limit       int
}

type Gateway struct {
	ID          int64
	ThreadID    int64
	Name        string
	AgentID     int64
	TokenHash   string
	Permissions string
	ExpiresAt   time.Time
	RevokedAt   *time.Time

	IssuerSuspended bool
}

// Bounds of a personal code, counted in characters.
const (
	PersonalCodeMinLength = 8
	PersonalCodeMaxLength = 160
)

const BrowserSessionTTL = 30 * 24 * time.Hour

// ValidateLogin returns the canonical form of a user login: 2 to 63 lowercase
// ASCII letters, digits or hyphens, not starting with a hyphen.
func ValidateLogin(raw string) (string, *Refusal) {
	login := strings.ToLower(strings.TrimSpace(raw))
	outside := func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' }
	if len(login) < 2 || len(login) > 63 || login[0] == '-' || strings.IndexFunc(login, outside) >= 0 {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"The login must be 2 to 63 characters: lowercase letters, digits, and hyphens.",
			"Choose another login.",
			apiv3.FieldProblem{Name: "login", Problem: "format"},
		)
	}
	return login, nil
}

// ValidateEmail returns the canonical form of an e-mail address: no space, one
// "@" after a non-empty local part, and a dotted domain without empty labels.
func ValidateEmail(raw string) (string, *Refusal) {
	email := strings.ToLower(strings.TrimSpace(raw))
	local, host, found := strings.Cut(email, "@")
	labels := strings.Split(host, ".")
	if len(email) > 254 || !found || local == "" || strings.Contains(host, "@") ||
		strings.IndexFunc(email, unicode.IsSpace) >= 0 || len(labels) < 2 || slices.Contains(labels, "") {
		problem := "format"
		if email == "" {
			problem = "missing"
		}
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"The e-mail address is missing or malformed.",
			"Enter an address like name@domain.com.",
			apiv3.FieldProblem{Name: "email", Problem: problem},
		)
	}
	return email, nil
}

// ValidatePersonalCode checks the length of a personal code. The caller passes
// the normalized text, the one that gets hashed.
func ValidatePersonalCode(normalized string) *Refusal {
	n := utf8.RuneCountInString(normalized)
	if n < PersonalCodeMinLength || n > PersonalCodeMaxLength {
		return InvalidInput(
			apiv3.CodeCodeTooShort,
			"Personal code must be between 8 and 160 characters.",
			"Choose a personal code of at least 8 characters.",
			apiv3.FieldProblem{Name: "personal_code", Problem: "must be between 8 and 160 characters"},
		)
	}
	return nil
}

const DisplayNameMaxLength = 100

func ValidateDisplayName(raw string) (string, *Refusal) {
	name := strings.TrimSpace(raw)
	if runes := utf8.RuneCountInString(name); runes < 1 || runes > DisplayNameMaxLength {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"The display name must be 1 to 100 characters.",
			"Enter a display name of 1 to 100 characters.",
			apiv3.FieldProblem{Name: "display_name", Problem: "length"},
		)
	}
	return name, nil
}

func ValidateMachineName(raw string) (string, *Refusal) {
	name := strings.TrimSpace(raw)
	if len(name) < 1 || len(name) > 63 {
		return "", InvalidInput(
			apiv3.CodeInvalidMachine,
			"Machine name must be between 1 and 63 characters.",
			"Provide a non-empty machine name up to 63 characters.",
			apiv3.FieldProblem{Name: "machine", Problem: "must be between 1 and 63 characters"},
		)
	}
	if IsHumanAddressSuffix(name) {
		return "", InvalidInput(
			apiv3.CodeInvalidMachine,
			"Machine name '"+HumanAddressSuffix+"' is reserved for human addresses.",
			"Choose a different machine name.",
			apiv3.FieldProblem{Name: "machine", Problem: "is reserved"},
		)
	}
	return name, nil
}

// OperatorEntryNotEnrollable: an administration entry is not a machine, no
// enrollment.
func OperatorEntryNotEnrollable() *Refusal {
	return Conflict(
		apiv3.CodeInvalidMachine,
		"An administration entry is not a machine: no enrollment.",
		"Choose a different machine name.",
	)
}

func NormalizeUserCode(raw string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return strings.ToUpper(cleaned)
}
