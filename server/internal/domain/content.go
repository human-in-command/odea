package domain

import (
	"regexp"
	"time"
)

// Content domain: documents, attachments, decks, blocks, gateways — core types.

// Content length and size bounds aligned with the database schema.
const (
	DocumentTitleMinLen      = 1
	DocumentTitleMaxLen      = 200
	DocumentContentMinLen    = 1
	DocumentContentMaxLen    = 100000
	SectionDescriptionMaxLen = 400
	SectionContentMaxLen     = 600

	AttachmentNameMinLen = 1

	BlockCaptionMaxLen = 500
	RemarkBodyMinLen   = 1
	RemarkBodyMaxLen   = 200000
	ProposalReasonMax  = 500

	GatewayNameMinLen      = 2
	GatewayNameMaxLen      = 40
	GatewayDefaultDuration = 24 * time.Hour
	GatewayMaxDuration     = 8760 * time.Hour

	GatewayPermissionReadWrite = "read_write"
	GatewayPermissionReadOnly  = "read_only"
	GatewayPermissionWriteOnly = "write_only"
	GatewayPermissionReadAsk   = "read_ask"

	SecretNoteMaxLen             = 200
	SecretDefaultTTL             = 24 * time.Hour
	SecretMaxTTL                 = 7 * 24 * time.Hour
	SecretKeySizeBytes           = 32
	SecretNonceSizeBytes         = 12
	HumanSecretLabelMaxLen       = 120
	HumanSecretValueMaxBytes     = 64 * 1024
	HumanSecretDefaultTTLMinutes = 15
	HumanSecretMinTTLMinutes     = 1
	HumanSecretMaxTTLMinutes     = 60
)

var AllowedAttachmentContentTypes = map[string]struct{}{
	"image/png":                {},
	"image/jpeg":               {},
	"image/gif":                {},
	"image/webp":               {},
	"application/pdf":          {},
	"application/zip":          {},
	"video/mp4":                {},
	"video/webm":               {},
	"audio/mpeg":               {},
	"audio/wav":                {},
	"audio/mp4":                {},
	"audio/ogg":                {},
	"audio/flac":               {},
	"text/plain":               {},
	"application/octet-stream": {},
}

type ThreadSummary struct {
	ID             int64
	Subject        string
	State          string
	Scope          string
	Access         string
	TeamVisibility string
	OwnerUserID    *int64
	TeamID         *int64
	CreatedBy      int64
	LastMessageID  *int64
}

type ActorIdentity struct {
	AgentID          int64
	Name             string
	Machine          string
	AgentType        string
	Repo             string
	SessionID        *int64
	SessionCode      string
	SessionRole      string
	External         bool
	PublicNameSource string
	OwnerDisplayName string
	PublicRef        string
}

func (a ActorIdentity) Handle() string {
	if a.Name != "" && a.Machine != "" {
		return a.Name + "@" + a.Machine
	}
	return a.Name
}

type Document struct {
	ID             int64
	ThreadID       int64
	DeckID         *int64
	Title          string
	Content        string
	Version        int
	CreatedBy      int64
	CreatedSession *int64
	Author         ActorIdentity
	Audience       string
	Display        string
	PinnedAt       *time.Time
	PinnedBy       string
	CreatedAt      time.Time
	AttachedAt     *time.Time
	ArchivedAt     *time.Time
	ArchivedBy     string
	RemarkCount    int
}

type Attachment struct {
	ID             int64
	ThreadID       int64
	MessageID      *int64
	Name           string
	ContentType    string
	SizeBytes      int64
	SHA256         string
	ObjectKey      string
	ContentKeyID   *string
	CreatedBy      int64
	CreatedSession *int64
	Author         ActorIdentity
	CreatedAt      time.Time
	ArchivedAt     *time.Time
	ArchivedBy     string
}

type Deck struct {
	Earlier                *EarlierAnswers
	Corrections            []Correction
	ID                     int64
	ThreadID               int64
	OriginThreadID         int64
	OriginThreadSubject    string
	IsOrigin               bool
	AccessMode             string
	OriginHasActiveGateway bool
	AttachedThreads        []DeckThreadLink
	Title                  string
	OwnerAgent             int64
	CreatedSession         *int64
	Owner                  ActorIdentity
	Nature                 string
	Choices                []DeckChoice
	Audience               string
	Question               *string  // what the deck asks, one line; nil: none
	Turn                   DeckTurn // computed by the service, never stored
	State                  string
	Round                  int
	ReadyAt                *time.Time
	ReadyBy                *int64
	ReadySession           *int64
	ReviewedAt             *time.Time
	LegacyDocumentID       *int64
	CreatedAt              time.Time
	ArchivedAt             *time.Time
	ArchivedBy             string
	PinnedAt               *time.Time
	PinnedBy               string
	Blocks                 []Block
	GlobalRemarks          []BlockRemark
	Favorites              []FavoriteMark
	FavoritesRemoved       int
}

// Block represents an ordered item inside a review deck.
type Block struct {
	Correction     *Correction
	ID             int64
	DeckID         int64
	ThreadID       int64
	Position       int
	Round          int
	Type           string
	Content        *string
	AttachmentID   *int64
	Attachment     *BlockAttachment
	SectionID      *int64
	Caption        *string
	Status         *string
	Choices        []DeckChoice // offered to the human, resolved by BlockChoices; empty: no decision
	Recommended    *int         // 1-based index of the recommended choice; nil: none
	Beside         *bool        // beside the panel before it, or below; nil: deposited before agent-made layouts
	PanelID        *int64       // the block that opens the panel this one is a content of; nil: a panel of its own
	HasContents    bool         // opens a panel that holds other live blocks
	Version        int
	Revised        bool
	Favorite       bool
	RecordedAt     int
	FirstEdit      int
	CreatedBy      int64
	CreatedSession *int64
	OwnerAgent     int64
	UpdatedBy      int64
	UpdatedSession *int64
	Author         ActorIdentity
	Owner          ActorIdentity
	UpdatedByActor ActorIdentity
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ArchivedAt     *time.Time
	ArchivedBy     *int64
	Remarks        []BlockRemark
	OpenProposals  []BlockProposal
	Claim          PanelClaim
	Progress       PanelProgress
}

type BlockVersion struct {
	ID           int64
	BlockID      int64
	Version      int
	Round        int
	Operation    string
	Content      *string
	AttachmentID *int64
	Caption      *string
	Position     int
	Archived     bool
	Status       *string
	ProposalID   *int64
	ByAgent      int64
	BySession    *int64
	Author       ActorIdentity
	At           time.Time
}

type BlockRemark struct {
	ID            int64
	BlockID       *int64
	DeckID        int64
	ThreadID      int64
	Round         int
	ReplyTo       *int64
	Body          string
	ByAgent       int64
	BySession     *int64
	Author        ActorIdentity
	At            time.Time
	Anchor        []byte
	AnchorVersion *int
	ResolvedAt    *time.Time
	ResolvedBy    string
}

type BlockProposal struct {
	ID             int64
	BlockID        int64
	DeckID         int64
	ThreadID       int64
	Operation      string
	Content        *string
	Caption        *string
	Reason         *string
	VersionBase    int
	State          string
	ByAgent        int64
	BySession      *int64
	Author         ActorIdentity
	At             time.Time
	DecidedBy      *int64
	DecidedSession *int64
	DecidedAt      *time.Time
	DecisionReason *string
	ResultVersion  *int
}

type GatewayRecord struct {
	ID              int64
	ThreadID        int64
	Name            string
	AgentID         int64
	Salt            string
	CodeHash        string
	TokenHash       *string
	CreatedBy       string
	CreatedByUserID *int64
	CreatedAt       time.Time
	ExpiresAt       time.Time
	ActivatedAt     *time.Time
	LastSeenAt      *time.Time
	RevokedAt       *time.Time
	RevokedByUser   string
	IncludeHistory  bool
	SinceMessageID  *int64
	ReadUpTo        *int64
	Permissions     string
	IssuerSuspended bool
}

func (g GatewayRecord) NormalizedPermissions() string {
	switch g.Permissions {
	case GatewayPermissionReadOnly, GatewayPermissionWriteOnly, GatewayPermissionReadAsk:
		return g.Permissions
	default:
		return GatewayPermissionReadWrite
	}
}

func (g GatewayRecord) CanRead() bool {
	switch g.NormalizedPermissions() {
	case GatewayPermissionReadWrite, GatewayPermissionReadOnly, GatewayPermissionReadAsk:
		return true
	default:
		return false
	}
}

func (g GatewayRecord) CanWrite() bool {
	switch g.NormalizedPermissions() {
	case GatewayPermissionReadWrite, GatewayPermissionWriteOnly:
		return true
	default:
		return false
	}
}

// CanAsk reports whether this gateway may submit structured questions to the thread human.
func (g GatewayRecord) CanAsk() bool {
	switch g.NormalizedPermissions() {
	case GatewayPermissionReadWrite, GatewayPermissionWriteOnly, GatewayPermissionReadAsk:
		return true
	default:
		return false
	}
}

// AllowedActions returns the human-readable list of allowed gateway capabilities.
func (g GatewayRecord) AllowedActions() []string {
	switch g.NormalizedPermissions() {
	case GatewayPermissionReadOnly:
		return []string{"read", "wait"}
	case GatewayPermissionWriteOnly:
		return []string{"write", "ask", "deposit a document"}
	case GatewayPermissionReadAsk:
		return []string{"read", "ask", "wait"}
	default:
		return []string{"read", "write", "ask", "deposit a document", "wait"}
	}
}

func (g GatewayRecord) State(now time.Time) GatewayState {
	return GatewayStateOf(g.RevokedAt != nil, !g.ExpiresAt.After(now), g.ActivatedAt != nil)
}

func GatewayStateOf(revoked, expired, activated bool) GatewayState {
	switch {
	case revoked:
		return GatewayStateRevoked
	case expired:
		return GatewayStateExpired
	case activated:
		return GatewayStateActive
	default:
		return GatewayStateToActivate
	}
}

func GatewayHistoryWord(includeHistory bool) string {
	if includeHistory {
		return "tout"
	}
	return "depuis"
}

func (g GatewayRecord) HistoryScope() string {
	if g.IncludeHistory {
		return "all"
	}
	return "since_creation"
}

type GatewayMessage struct {
	ID           int64
	Kind         string
	Author       string
	AuthorKind   string
	AuthorHandle string
	Content      string
	CreatedAt    time.Time
	// ReplyTo, Document and the Attachment fields are set only when the guest may
	// read what they name.
	ReplyTo               *int64
	Document              *GatewayDocumentRef
	AttachmentID          int64
	AttachmentName        string
	AttachmentContentType string
	// Mine is true when this guest wrote the message.
	Mine  bool
	Event GuestThreadEvent
}

// GatewayDocumentRef names the document linked to a guest message, under the
// number the guest reads it with.
type GatewayDocumentRef struct {
	ID    int64
	Title string
}

var (
	reSectionTableRow = regexp.MustCompile(`^\s*\|.*\|\s*$`)
	reSectionTableSep = regexp.MustCompile(`^\s*\|[\s:-]+\|`)
)

var choiceKeyPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

func (p GatewayProposal) NormalizedPermissions() string {
	return GatewayRecord{Permissions: p.Permissions}.NormalizedPermissions()
}

func (p GatewayProposal) HistoryScope() string {
	return GatewayRecord{IncludeHistory: p.IncludeHistory}.HistoryScope()
}

var (
	headerHeadingPattern = regexp.MustCompile(`^\s{0,3}#{1,6}\s+\S`)
	headerTablePattern   = regexp.MustCompile(`^\s*\|`)
	headerCodePattern    = regexp.MustCompile(`^\s{0,3}(` + "```" + `|~~~)`)
)
