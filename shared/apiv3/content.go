package apiv3

import "encoding/json"

// DeckChoice is one choice offered by a panel of the deck.
type DeckChoice struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Default bool   `json:"default"`
	Resume  bool   `json:"resume"`
}

// BlockAttachment is the attachment object of a block. A block whose
// attachment row is gone keeps the id with a deleted placeholder.
type BlockAttachment struct {
	Deleted bool   `json:"deleted"`
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Type    string `json:"type"`
}

// BlockPreviousVerdict is the verdict a superseded version carried,
// surfaced while the current version is still undecided.
type BlockPreviousVerdict struct {
	// exception: previous verdict status is a deck-authored choice key (open list).
	Status  string `json:"status"`
	Version int    `json:"version"`
}

// RemarkResponse is the remark wire shape, on a deck and inside a block.
// anchor is the remark's own JSON, returned as stored.
// secret_like is always empty: remarks are not scanned for secrets.
type RemarkResponse struct {
	Anchor        json.RawMessage    `json:"anchor"`
	AnchorState   *RemarkAnchorState `json:"anchor_state"`
	AnchorVersion *int               `json:"anchor_version"`
	At            string             `json:"at"`
	Author        ActorIdentity      `json:"author"`
	Block         *int64             `json:"block"`
	BlockID       *int64             `json:"block_id"`
	Body          string             `json:"body"`
	By            ActorIdentity      `json:"by"`
	CreatedAt     string             `json:"created_at"`
	ID            int64              `json:"id"`
	ReplyTo       *int64             `json:"reply_to"`
	ResolvedAt    *string            `json:"resolved_at"`
	ResolvedBy    *string            `json:"resolved_by"`
	Round         int                `json:"round"`
	SecretLike    []string           `json:"secret_like"`
}

// BlockResponse is the block wire shape, shared by the deck, the block
// handlers and the UI.
// previous_content and previous_verdict are set afterwards when a superseded
// version exists. secret_like is always empty.
type BlockResponse struct {
	AnnouncedAt     *string               `json:"announced_at"`
	Archived        bool                  `json:"archived"`
	ArchivedAt      *string               `json:"archived_at"`
	Attachment      *BlockAttachment      `json:"attachment"`
	Author          ActorIdentity         `json:"author"`
	Beside          *bool                 `json:"beside"`
	Caption         *string               `json:"caption"`
	ChangedAt       *string               `json:"changed_at,omitempty"`
	Choices         []DeckChoice          `json:"choices"`
	Content         *string               `json:"content"`
	Correction      *BlockCorrection      `json:"correction,omitempty"`
	CreatedAt       string                `json:"created_at"`
	DeckID          int64                 `json:"deck_id"`
	Description     *string               `json:"description"`
	DocumentID      int64                 `json:"document_id"`
	Favorite        bool                  `json:"favorite,omitempty"`
	Heading         *string               `json:"heading"`
	HeadingOnly     bool                  `json:"heading_only"`
	ID              int64                 `json:"id"`
	ModifiedAt      string                `json:"modified_at"`
	ModifiedBy      ActorIdentity         `json:"modified_by"`
	OpenProposals   []int64               `json:"open_proposals"`
	Owner           ActorIdentity         `json:"owner"`
	Panel           *int64                `json:"panel"`
	Position        int                   `json:"position"`
	PreviousContent *string               `json:"previous_content,omitempty"`
	PreviousVerdict *BlockPreviousVerdict `json:"previous_verdict,omitempty"`
	Progress        *PanelProgress        `json:"progress"`
	// Recommended is the 1-based index of the choice the author recommends; null when none.
	Recommended *int             `json:"recommended"`
	Remarks     []RemarkResponse `json:"remarks"`
	Round       int              `json:"round"`
	SecretLike  []string         `json:"secret_like"`
	Section     *int64           `json:"section"`
	// exception: block status is a deck-authored choice key (open list), not a closed list.
	Status       *string        `json:"status"`
	ThreadID     int64          `json:"thread_id"`
	Title        *string        `json:"title"`
	Type         BlockType      `json:"type"`
	Version      int            `json:"version"`
	Writer       *ActorIdentity `json:"writer"`
	WritingSince *string        `json:"writing_since"`
}

// BlockVersionItem is one version in a block's history. attachment and piece_id
// carry the same attachment id; content, caption, status and proposal are null
// when the version has none.
type BlockVersionItem struct {
	Archived   bool                  `json:"archived"`
	At         string                `json:"at"`
	Attachment *int64                `json:"attachment"`
	By         ActorIdentity         `json:"by"`
	Caption    *string               `json:"caption"`
	Content    *string               `json:"content"`
	Operation  BlockVersionOperation `json:"operation"`
	PieceID    *int64                `json:"piece_id"`
	Position   int                   `json:"position"`
	Proposal   *int64                `json:"proposal"`
	// exception: version status is a deck-authored choice key (open list), stored as written.
	Status  *string `json:"status"`
	Version int     `json:"version"`
}

// BlockVersionsResponse is GET .../blocks/{id}/versions, newest first. items and
// versions are the same list, always [] when empty, never null.
type BlockVersionsResponse struct {
	Block    BlockResponse      `json:"block"`
	Items    []BlockVersionItem `json:"items"`
	Total    int                `json:"total"`
	Versions []BlockVersionItem `json:"versions"`
}

// BlockCreatedResponse is POST .../decks/{id}/blocks: the new block, with its
// identifiers repeated at the top level.
type BlockCreatedResponse struct {
	Block              BlockResponse `json:"block"`
	DocumentID         int64         `json:"document_id"`
	HumanSeesChangeNow bool          `json:"human_sees_change_now"`
	ID                 int64         `json:"id"`
	Position           int           `json:"position"`
	Round              int           `json:"round"`
	Type               BlockType     `json:"type"`
	Version            int           `json:"version"`
	Warnings           []DeckWarning `json:"warnings"`
}

// BlockEditedResponse is PATCH .../blocks/{id}: the block as it now reads, with the
// warnings its deck now carries, [] when none.
type BlockEditedResponse struct {
	BlockResponse
	HumanSeesChangeNow bool          `json:"human_sees_change_now"`
	Warnings           []DeckWarning `json:"warnings"`
}

// DeckWrittenResponse is a deck returned by a write (create, edit), with the warnings
// it now carries, [] when none.
type DeckWrittenResponse struct {
	DeckResponse
	HumanSeesChangeNow bool          `json:"human_sees_change_now"`
	Warnings           []DeckWarning `json:"warnings"`
}

// BlockChangedResponse is the answer of a change to one block (status): the
// block as it now reads and who was woken, [] when nobody.
type BlockChangedResponse struct {
	Block BlockResponse `json:"block"`
	Woken []string      `json:"woken"`
}

// BlockRemarkCreatedResponse is POST .../blocks/{id}/remarks. anchor_resumed and
// replies_to are present only on a reply.
type BlockRemarkCreatedResponse struct {
	AnchorResumed *bool          `json:"anchor_resumed,omitempty"`
	BlockID       int64          `json:"block_id"`
	Remark        RemarkResponse `json:"remark"`
	RepliesTo     *int64         `json:"replies_to,omitempty"`
	Woken         []string       `json:"woken"`
}

// RemarkResolutionResponse is POST .../remarks/{id}/resolve and /reopen.
type RemarkResolutionResponse struct {
	Already bool           `json:"already"`
	Remark  RemarkResponse `json:"remark"`
}

// DocumentHumanState is the human read state of a document or deck.
type DocumentHumanState struct {
	Human    *string        `json:"human"`
	State    HumanReadState `json:"state"`
	Comment  *string        `json:"comment"`
	OpenedAt *string        `json:"opened_at"`
	FiledAt  *string        `json:"filed_at"`
}

// DocumentResponse is the single-document wire shape: content is only present
// when the reader asked for it (detail reads, not list reads).
type DocumentResponse struct {
	ID         int64            `json:"id"`
	ThreadID   int64            `json:"thread_id"`
	DeckID     *int64           `json:"deck_id"`
	Title      string           `json:"title"`
	Version    int              `json:"version"`
	Author     ActorIdentity    `json:"author"`
	Audience   DocumentAudience `json:"audience"`
	Pinned     bool             `json:"pinned"`
	PinnedAt   *string          `json:"pinned_at"`
	PinnedBy   *string          `json:"pinned_by"`
	CreatedAt  string           `json:"created_at"`
	ArchivedAt *string          `json:"archived_at"`
	ArchivedBy *string          `json:"archived_by"`
	// SecretLike is always an empty array: documents are not scanned for secrets.
	SecretLike []string `json:"secret_like"`
	Content    *string  `json:"content,omitempty"`
}

// DocumentListItemResponse is one row of the document list.
type DocumentListItemResponse struct {
	DocumentResponse
	AudienceHuman        *string            `json:"audience_human"`
	Remarks              int                `json:"remarks"`
	HumanState           DocumentHumanState `json:"human_state"`
	PreviewAttachmentIDs []int64            `json:"preview_attachment_ids"`
	Excerpt              string             `json:"excerpt"`
	HasImages            bool               `json:"has_images"`
	HasText              bool               `json:"has_text"`
	HasFiles             bool               `json:"has_files"`
}

// DocumentListResponse is GET /api/v3/threads/{thread_id}/documents.
type DocumentListResponse struct {
	Items      []DocumentListItemResponse `json:"items"`
	Total      int                        `json:"total"`
	HasMore    bool                       `json:"has_more"`
	NextCursor *string                    `json:"next_cursor"`
}

// DocumentDetailResponse is GET /api/v3/threads/{thread_id}/documents/{document_id}.
type DocumentDetailResponse struct {
	DocumentResponse
	HumanState DocumentHumanState `json:"human_state"`
	Refs       *TextRefsResponse  `json:"refs,omitempty"`
}

// DocumentMessageLine identifies the system message emitted for a replacement.
type DocumentMessageLine struct {
	ID int64 `json:"id"`
}

// DocumentReplaceResponse is POST /api/v3/threads/{thread_id}/documents/{document_id}/version.
type DocumentReplaceResponse struct {
	DocumentResponse
	Unchanged bool                 `json:"unchanged"`
	Line      *DocumentMessageLine `json:"line,omitempty"`
}

// DeckThreadLinkResponse is one thread the deck is attached to, besides its origin.
type DeckThreadLinkResponse struct {
	ThreadID      int64          `json:"thread_id"`
	ThreadSubject string         `json:"thread_subject"`
	ThreadState   ThreadState    `json:"thread_state"`
	IsOrigin      bool           `json:"is_origin"`
	AccessMode    DeckAccessMode `json:"access_mode"`
	Pinned        bool           `json:"pinned"`
	PinnedAt      *string        `json:"pinned_at"`
	PinnedBy      *string        `json:"pinned_by"`
	AttachedAt    string         `json:"attached_at"`
}

// DeckRoundResponse is one round of the deck timeline.
type DeckRoundResponse struct {
	N          int     `json:"n"`
	ReadyAt    *string `json:"ready_at"`
	ReviewedAt *string `json:"reviewed_at"`
}

// DeckResponse is the deck wire shape. Blocks stay the block object's own payload,
// so they are only present when the reader asked for them.
type DeckResponse struct {
	Answered               bool                     `json:"answered,omitempty"`
	ID                     int64                    `json:"id"`
	ThreadID               int64                    `json:"thread_id"`
	OriginThreadID         int64                    `json:"origin_thread_id"`
	OriginThreadSubject    string                   `json:"origin_thread_subject"`
	IsOrigin               bool                     `json:"is_origin"`
	AccessMode             DeckAccessMode           `json:"access_mode"`
	EffectiveAccessMode    DeckAccessMode           `json:"effective_access_mode"`
	OriginHasActiveGateway bool                     `json:"origin_has_active_gateway"`
	AttachedThreads        []DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount          int                      `json:"attached_count"`
	Title                  string                   `json:"title"`
	Nature                 DeckNature               `json:"nature"`
	Choices                []DeckChoice             `json:"choices"`
	LaidOut                bool                     `json:"laid_out"`
	Audience               DocumentAudience         `json:"audience"`
	Question               *string                  `json:"question"`
	Turn                   DeckTurn                 `json:"turn"`
	State                  DeckState                `json:"state"`
	Round                  int                      `json:"round"`
	ReadyAt                *string                  `json:"ready_at"`
	ReviewedAt             *string                  `json:"reviewed_at"`
	LegacyDocumentID       *int64                   `json:"legacy_document_id"`
	Owner                  ActorIdentity            `json:"owner"`
	CreatedAt              string                   `json:"created_at"`
	Archived               bool                     `json:"archived"`
	ArchivedAt             *string                  `json:"archived_at"`
	ArchivedBy             *string                  `json:"archived_by"`
	Pinned                 bool                     `json:"pinned"`
	PinnedAt               *string                  `json:"pinned_at"`
	PinnedBy               *string                  `json:"pinned_by"`
	StructureOrigin        *StructureOrigin         `json:"structure_origin,omitempty"`
	BlockCount             int                      `json:"block_count"`
	Blocks                 *[]BlockResponse         `json:"blocks,omitempty"`
	Rounds                 *[]DeckRoundResponse     `json:"rounds,omitempty"`
}

// DeckListItemResponse is one row of the deck list, with the aggregates its screen
// shows and the preview of the content.
type DeckListItemResponse struct {
	DeckResponse
	AudienceHuman        *string            `json:"audience_human"`
	ModifiedAt           string             `json:"modified_at"`
	Remarks              int                `json:"remarks"`
	ToReview             int                `json:"to_review"`
	VersionMax           int                `json:"version_max"`
	HumanState           DocumentHumanState `json:"human_state"`
	PreviewAttachmentIDs []int64            `json:"preview_attachment_ids"`
	Excerpt              string             `json:"excerpt"`
	HasImages            bool               `json:"has_images"`
	HasText              bool               `json:"has_text"`
	HasFiles             bool               `json:"has_files"`
}

// DeckListResponse is GET /api/v3/threads/{thread_id}/decks.
type DeckListResponse struct {
	Items      []DeckListItemResponse `json:"items"`
	Total      int                    `json:"total"`
	HasMore    bool                   `json:"has_more"`
	NextCursor *string                `json:"next_cursor"`
}

// DeckFeedbackLookup is the last feedback round of a deck: when the human sent it,
// and the blocks an agent added or edited since.
type DeckFeedbackLookup struct {
	At  string  `json:"at"`
	New []int64 `json:"new"`
}

// DeckDetailResponse is one deck read, with the aggregates only the detail screen
// asks for. Feedback and refs stay absent when there is nothing to report.
type DeckDetailResponse struct {
	DeckResponse
	HumanSeesChangeNow bool                `json:"human_sees_change_now"`
	ModifiedAt         string              `json:"modified_at"`
	GlobalRemarks      []RemarkResponse    `json:"global_remarks"`
	OpenProposals      int                 `json:"open_proposals"`
	ToReview           int                 `json:"to_review"`
	HumanState         DocumentHumanState  `json:"human_state"`
	Feedback           *DeckFeedbackLookup `json:"feedback,omitempty"`
	Refs               *TextRefsResponse   `json:"refs,omitempty"`
	// PendingRemarkIDs are the human's open remarks the next feedback carries, the
	// round the send or the validate will close; empty for an agent, which has no round.
	PendingRemarkIDs []int64 `json:"pending_remark_ids"`
	PendingRemarks   int     `json:"pending_remarks"`
}

type UIDeckDetailResponse struct {
	DeckDetailResponse
	OriginAnswerable bool              `json:"origin_answerable,omitempty"`
	VersionView      *DeckVersionView  `json:"version_view,omitempty"`
	Reader           *DeckReaderDetail `json:"reader,omitempty"`
	Preparation      *DeckPreparation  `json:"preparation,omitempty"`
}

type DeckVersionView struct {
	Since   int                `json:"since"`
	Hidden  []int64            `json:"hidden"`
	Removed []DeckRemovedPanel `json:"removed"`
}

type DeckRemovedPanel struct {
	ID      int64  `json:"id"`
	Excerpt string `json:"excerpt"`
}

// DeckReadyResponse is POST /api/v3/threads/{thread_id}/decks/{document_id}/ready.
type DeckReadyResponse struct {
	Deck               DeckResponse `json:"deck"`
	HumanSeesChangeNow bool         `json:"human_sees_change_now"`
	Round              int          `json:"round"`
	Blocks             int          `json:"blocks"`
	Files              int          `json:"files"`
	// Warnings never refuse the call: they tell what the delivered deck still lacks, [] when nothing.
	Warnings []DeckWarning `json:"warnings"`
}

// DeckLifecycleResponse is a deck returned by an archive, pin or audience gesture,
// with the agents the gesture woke.
type DeckLifecycleResponse struct {
	DeckResponse
	Woken []string `json:"woken"`
}

// DeckAttachResponse is the outcome of attaching a deck to another thread.
type DeckAttachResponse struct {
	DocumentID          int64                    `json:"document_id"`
	DeckID              int64                    `json:"deck_id"`
	Title               string                   `json:"title"`
	OriginThreadID      int64                    `json:"origin_thread_id"`
	TargetThreadID      int64                    `json:"target_thread_id"`
	AccessMode          DeckAccessMode           `json:"access_mode"`
	EffectiveAccessMode DeckAccessMode           `json:"effective_access_mode"`
	Audience            DocumentAudience         `json:"audience"`
	Already             bool                     `json:"already"`
	MessageID           int64                    `json:"message_id"`
	AttachedThreads     []DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount       int                      `json:"attached_count"`
}

// DeckDetachResponse is POST /api/v3/threads/{thread_id}/decks/{document_id}/detach.
type DeckDetachResponse struct {
	DocumentID     int64  `json:"document_id"`
	DeckID         int64  `json:"deck_id"`
	Title          string `json:"title"`
	OriginThreadID int64  `json:"origin_thread_id"`
	TargetThreadID int64  `json:"target_thread_id"`
	Detached       bool   `json:"detached"`
	MessageID      int64  `json:"message_id"`
}

// DeckThreadsResponse is GET /api/v3/threads/{thread_id}/decks/{document_id}/threads.
type DeckThreadsResponse struct {
	DocumentID      int64                    `json:"document_id"`
	OriginThreadID  int64                    `json:"origin_thread_id"`
	Threads         []DeckThreadLinkResponse `json:"threads"`
	AttachedThreads []DeckThreadLinkResponse `json:"attached_threads"`
	AttachedCount   int                      `json:"attached_count"`
}

// DeckAccessModeResponse is PATCH /api/v3/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}.
type DeckAccessModeResponse struct {
	DocumentID          int64          `json:"document_id"`
	DeckID              int64          `json:"deck_id"`
	Title               string         `json:"title"`
	OriginThreadID      int64          `json:"origin_thread_id"`
	TargetThreadID      int64          `json:"target_thread_id"`
	AccessMode          DeckAccessMode `json:"access_mode"`
	EffectiveAccessMode DeckAccessMode `json:"effective_access_mode"`
	Changed             bool           `json:"changed"`
	MessageID           int64          `json:"message_id"`
}

// DeckFileLineResponse is the thread message that reports a deposited deck file.
type DeckFileLineResponse struct {
	Grouped bool  `json:"grouped"`
	ID      int64 `json:"id"`
}

// DeckFileResponse is POST /api/v3/threads/{thread_id}/decks/{document_id}/files.
type DeckFileResponse struct {
	Block              BlockResponse         `json:"block"`
	HumanSeesChangeNow bool                  `json:"human_sees_change_now"`
	Line               *DeckFileLineResponse `json:"line,omitempty"`
	Round              int                   `json:"round"`
	Warnings           []DeckWarning         `json:"warnings"`
}

// AttachmentResponse is the wire shape of one attachment, shared by the upload,
// list and deck-block reads. DeckID and DocumentTitle are only set by the list
// endpoint, which joins the deck that carries the attachment.
type AttachmentResponse struct {
	ID            int64         `json:"id"`
	ThreadID      int64         `json:"thread_id"`
	MessageID     *int64        `json:"message_id"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	ContentType   string        `json:"content_type"`
	Size          int64         `json:"size"`
	SHA256        string        `json:"sha256"`
	Author        ActorIdentity `json:"author"`
	CreatedAt     string        `json:"created_at"`
	ArchivedAt    *string       `json:"archived_at"`
	ArchivedBy    *string       `json:"archived_by"`
	DeckID        int64         `json:"deck_id,omitempty"`
	DocumentTitle string        `json:"document_title,omitempty"`
}

// AttachmentUploadMessage describes the carrier message created for an upload.
type AttachmentUploadMessage struct {
	ID      int64          `json:"id"`
	Display MessageDisplay `json:"display,omitempty"`
}

// AttachmentUploadResponse is POST /api/v3/threads/{thread_id}/attachments.
type AttachmentUploadResponse struct {
	Attachment AttachmentResponse       `json:"attachment"`
	Message    *AttachmentUploadMessage `json:"message,omitempty"`
}

// AttachmentArchiveResponse is an attachment after an archive or restore call.
type AttachmentArchiveResponse struct {
	Already    bool    `json:"already"`
	Archived   bool    `json:"archived"`
	ArchivedAt *string `json:"archived_at"`
	ArchivedBy *string `json:"archived_by"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	ThreadID   int64   `json:"thread_id"`
}

// AttachmentListResponse is GET /api/v3/threads/{thread_id}/attachments.
type AttachmentListResponse struct {
	Items      []AttachmentResponse `json:"items"`
	Total      int                  `json:"total"`
	HasMore    bool                 `json:"has_more"`
	NextCursor *string              `json:"next_cursor"`
}

// GatewayResponse is the gateway wire shape. code, doc, doc_link, link and
// to_send are absent until the entry link is set, and then hold either the
// value or null.
type GatewayResponse struct {
	ActivatedAt  *string              `json:"activated_at"`
	Code         OptionalNull[string] `json:"code,omitzero"`
	CreatedAt    string               `json:"created_at"`
	CreatedBy    string               `json:"created_by"`
	Doc          OptionalNull[string] `json:"doc,omitzero"`
	DocLink      OptionalNull[string] `json:"doc_link,omitzero"`
	ExpiresOn    string               `json:"expires_on"`
	HistoryScope GatewayHistoryScope  `json:"history_scope"`
	ID           int64                `json:"id"`
	Link         OptionalNull[string] `json:"link,omitzero"`
	Listening    bool                 `json:"listening"`
	Name         string               `json:"name"`
	Permissions  GatewayPermission    `json:"permissions"`
	ReadUpTo     *int64               `json:"read_up_to"`
	RevokedBy    *string              `json:"revoked_by"`
	RevokedOn    *string              `json:"revoked_on"`
	SeenOn       *string              `json:"seen_on"`
	State        GatewayState         `json:"state"`
	ThreadID     int64                `json:"thread_id"`
	ToSend       OptionalNull[string] `json:"to_send,omitzero"`
}

// GatewayListResponse is the answer of GET /api/v3/threads/{thread_id}/gateways.
type GatewayListResponse struct {
	Gateways []GatewayResponse `json:"gateways"`
}

// GatewayProposalResponse is the wire shape of a guest gateway proposal
// returned with HTTP 202 when an agent session requests a gateway change.
type GatewayProposalResponse struct {
	Action          GatewayProposalAction    `json:"action"`
	CreatedAt       string                   `json:"created_at"`
	DurationH       int                      `json:"duration_h"`
	HistoryScope    GatewayHistoryScope      `json:"history_scope"`
	ID              int64                    `json:"id"`
	Message         string                   `json:"message"`
	Name            string                   `json:"name"`
	Permissions     GatewayPermission        `json:"permissions"`
	RequesterHandle string                   `json:"requester_handle"`
	State           GatewayProposalWireState `json:"state"`
	TargetGatewayID *int64                   `json:"target_gateway_id"`
	ThreadID        int64                    `json:"thread_id"`
}

// EntrustHumanSecretResponse is returned when entrusting a secret for a human.
type EntrustHumanSecretResponse struct {
	ExpiresAt  string `json:"expires_at"`
	ForHuman   bool   `json:"for_human"`
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	MessageID  int64  `json:"message_id"`
	ThreadID   int64  `json:"thread_id"`
	TTLMinutes int    `json:"ttl_minutes"`
}

// DeckWarning is one warning of a deck write response. Message is plain text for
// the reader; Code is the stable value to branch on.
type DeckWarning struct {
	Code    DeckWarningCode    `json:"code"`
	Message string             `json:"message"`
	Panels  []DeckWarningPanel `json:"panels,omitempty"`
}
