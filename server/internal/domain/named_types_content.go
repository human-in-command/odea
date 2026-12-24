package domain

import "odea/shared/apiv3"

// Closed lists of the document objects: blocks and their remarks. Same rules as
// the messaging lists: untyped constants, X(s) for a stored value, Valid for input.

// RemarkAnchorState aliases apiv3.RemarkAnchorState so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type RemarkAnchorState = apiv3.RemarkAnchorState

// AllRemarkAnchorStates returns every remark anchor state.
func AllRemarkAnchorStates() []RemarkAnchorState { return apiv3.AllRemarkAnchorStates() }

// BlockVersionOperation aliases apiv3.BlockVersionOperation.
type BlockVersionOperation = apiv3.BlockVersionOperation

// Block version operations.
const (
	BlockVersionAdd     = "add"
	BlockVersionEdit    = "edit"
	BlockVersionMove    = "move"
	BlockVersionArchive = "archive"
	BlockVersionStatus  = "status"
	BlockVersionRestore = "restore"
)

// AllBlockVersionOperations returns every block version operation.
func AllBlockVersionOperations() []BlockVersionOperation {
	return apiv3.AllBlockVersionOperations()
}

// HumanSecretState is the lifecycle state of an Agent-to-Human secret.
type HumanSecretState string

// Human secret lifecycle states.
const (
	HumanSecretStateAvailable = "available"
	HumanSecretStateConsumed  = "consumed"
	HumanSecretStateDestroyed = "destroyed"
	HumanSecretStateExpired   = "expired"
)

// AllHumanSecretStates returns every human secret lifecycle state.
func AllHumanSecretStates() []HumanSecretState {
	return []HumanSecretState{
		HumanSecretStateAvailable,
		HumanSecretStateConsumed,
		HumanSecretStateDestroyed,
		HumanSecretStateExpired,
	}
}

// Valid reports whether s is one of the closed list.
func (s HumanSecretState) Valid() bool { return inList(s, AllHumanSecretStates()) }

// MessageSecretState is the lifecycle state of a message secret as reported on
// the wire: pending while it can be delivered, erased once it has been erased.
// It is distinct from HumanSecretState, which is the database-side lifecycle.
type MessageSecretState string

// Message secret states as reported on the wire.
const (
	MessageSecretStatePending = "pending"
	MessageSecretStateErased  = "erased"
)

// AllMessageSecretStates returns every wire-reported message secret state.
func AllMessageSecretStates() []MessageSecretState {
	return []MessageSecretState{
		MessageSecretStatePending,
		MessageSecretStateErased,
	}
}

// Valid reports whether s is one of the closed list.
func (s MessageSecretState) Valid() bool { return inList(s, AllMessageSecretStates()) }

// GatewayPermission aliases apiv3.GatewayPermission.
type GatewayPermission = apiv3.GatewayPermission

// GatewayHistoryScope aliases apiv3.GatewayHistoryScope.
type GatewayHistoryScope = apiv3.GatewayHistoryScope

// Gateway history scopes.
const (
	GatewayHistoryScopeAll           = "all"
	GatewayHistoryScopeSinceCreation = "since_creation"
)

// GatewayProposalAction aliases apiv3.GatewayProposalAction.
type GatewayProposalAction = apiv3.GatewayProposalAction

// GatewayProposalWireState aliases apiv3.GatewayProposalWireState.
type GatewayProposalWireState = apiv3.GatewayProposalWireState

// Gateway proposal wire states.
const (
	GatewayProposalWirePending  = "pending_approval"
	GatewayProposalWireApproved = "approved"
	GatewayProposalWireRejected = "rejected"
)

// AllGatewayProposalWireStates returns every gateway proposal wire state.
func AllGatewayProposalWireStates() []GatewayProposalWireState {
	return apiv3.AllGatewayProposalWireStates()
}

// GatewayState aliases apiv3.GatewayState.
type GatewayState = apiv3.GatewayState

// Gateway lifecycle states.
const (
	GatewayStateActive     = apiv3.GatewayStateActive
	GatewayStateExpired    = apiv3.GatewayStateExpired
	GatewayStateRevoked    = apiv3.GatewayStateRevoked
	GatewayStateToActivate = apiv3.GatewayStateToActivate
)

// AllGatewayStates returns every gateway lifecycle state.
func AllGatewayStates() []GatewayState { return apiv3.AllGatewayStates() }

// ForYouItemState is the state of a card in the "For You" inbox.
type ForYouItemState string

// For You item states.
const (
	ForYouItemStateNew      ForYouItemState = "new"
	ForYouItemStateModified ForYouItemState = "modified"
	ForYouItemStateFiled    ForYouItemState = "filed"
	ForYouItemStateOpen     ForYouItemState = "open"
)

// AllForYouItemStates returns every For You item state.
func AllForYouItemStates() []ForYouItemState {
	return []ForYouItemState{
		ForYouItemStateNew,
		ForYouItemStateModified,
		ForYouItemStateFiled,
		ForYouItemStateOpen,
	}
}

// Valid reports whether s is one of the closed list.
func (s ForYouItemState) Valid() bool { return inList(s, AllForYouItemStates()) }

// DeckAccessMode aliases apiv3.DeckAccessMode so domain, httpapi, and
// shared action DTOs use the closed list defined once in shared/apiv3.
type DeckAccessMode = apiv3.DeckAccessMode

// BlockType aliases apiv3.BlockType.
type BlockType = apiv3.BlockType

// Block types.
const (
	BlockTypeAttachment = apiv3.BlockTypeAttachment
	BlockTypeSection    = apiv3.BlockTypeSection
	BlockTypeText       = apiv3.BlockTypeText
)

// DeckNature aliases apiv3.DeckNature.
type DeckNature = apiv3.DeckNature

// Deck natures.
const (
	DeckNatureDecide = apiv3.DeckNatureDecide
	DeckNatureRead   = apiv3.DeckNatureRead
)

// DeckAudience is who a deck is addressed to.
type DeckAudience string

// Deck audiences.
const (
	DeckAudienceHuman  = "human"
	DeckAudienceAgents = "agents"
)

// AllDeckAudiences returns every deck audience.
func AllDeckAudiences() []DeckAudience {
	return []DeckAudience{DeckAudienceHuman, DeckAudienceAgents}
}

// Valid reports whether a is one of the closed list.
func (a DeckAudience) Valid() bool { return inList(a, AllDeckAudiences()) }

// DeckInboxComment is the status comment on a deck inbox item.
type DeckInboxComment string

// Deck inbox comments.
const (
	DeckInboxCommentAutomatic = "automatic"
	DeckInboxCommentDecided   = "decided"
	DeckInboxCommentRead      = "read"
	DeckInboxCommentUnopened  = "unopened"
)

// AllDeckInboxComments returns every deck inbox comment.
func AllDeckInboxComments() []DeckInboxComment {
	return []DeckInboxComment{
		DeckInboxCommentAutomatic,
		DeckInboxCommentDecided,
		DeckInboxCommentRead,
		DeckInboxCommentUnopened,
	}
}

// Valid reports whether c is one of the closed list.
func (c DeckInboxComment) Valid() bool { return inList(c, AllDeckInboxComments()) }

// ProposalOperation is the operation requested by a block proposal.
type ProposalOperation string

// Proposal operations.
const (
	ProposalOperationEdit    = "edit"
	ProposalOperationArchive = "archive"
)

// AllProposalOperations returns every block proposal operation.
func AllProposalOperations() []ProposalOperation {
	return []ProposalOperation{ProposalOperationEdit, ProposalOperationArchive}
}

// Valid reports whether o is one of the closed list.
func (o ProposalOperation) Valid() bool { return inList(o, AllProposalOperations()) }

// ProposalState is the lifecycle state of a block proposal.
type ProposalState string

// Proposal states.
const (
	ProposalStateOpen      = "open"
	ProposalStateAccepted  = "accepted"
	ProposalStateRejected  = "rejected"
	ProposalStateWithdrawn = "withdrawn"
)

// AllProposalStates returns every block proposal state.
func AllProposalStates() []ProposalState {
	return []ProposalState{
		ProposalStateOpen,
		ProposalStateAccepted,
		ProposalStateRejected,
		ProposalStateWithdrawn,
	}
}

// Valid reports whether s is one of the closed list.
func (s ProposalState) Valid() bool { return inList(s, AllProposalStates()) }

// DocumentAudience aliases apiv3.DocumentAudience.
type DocumentAudience = apiv3.DocumentAudience

// Document audiences.
const (
	DocumentAudienceAgents = apiv3.DocumentAudienceAgents
	DocumentAudienceHuman  = apiv3.DocumentAudienceHuman
)

// DeckFeedbackAction is the action taken in a deck feedback request.
type DeckFeedbackAction string

// Deck feedback actions.
const (
	DeckFeedbackActionSend     DeckFeedbackAction = "send"
	DeckFeedbackActionValidate DeckFeedbackAction = "validate"
)

// AllDeckFeedbackActions returns every deck feedback action.
func AllDeckFeedbackActions() []DeckFeedbackAction {
	return []DeckFeedbackAction{DeckFeedbackActionSend, DeckFeedbackActionValidate}
}

// Valid reports whether a is one of the closed list.
func (a DeckFeedbackAction) Valid() bool { return inList(a, AllDeckFeedbackActions()) }

// DeckFeedbackComment is the review comment code of a deck feedback response.
type DeckFeedbackComment string

// Deck feedback comments.
const (
	DeckFeedbackCommentAutomatic DeckFeedbackComment = "automatic"
	DeckFeedbackCommentDecided   DeckFeedbackComment = "decided"
	DeckFeedbackCommentRead      DeckFeedbackComment = "read"
	DeckFeedbackCommentUnopened  DeckFeedbackComment = "unopened"
)

// AllDeckFeedbackComments returns every deck feedback comment code.
func AllDeckFeedbackComments() []DeckFeedbackComment {
	return []DeckFeedbackComment{
		DeckFeedbackCommentAutomatic,
		DeckFeedbackCommentDecided,
		DeckFeedbackCommentRead,
		DeckFeedbackCommentUnopened,
	}
}

// Valid reports whether c is one of the closed list.
func (c DeckFeedbackComment) Valid() bool { return inList(c, AllDeckFeedbackComments()) }

// DeckFeedbackState is the state of a deck after feedback.
type DeckFeedbackState string

// Deck feedback states.
const (
	DeckFeedbackStateFiled    DeckFeedbackState = "filed"
	DeckFeedbackStateModified DeckFeedbackState = "modified"
	DeckFeedbackStateOpen     DeckFeedbackState = "open"
)

// AllDeckFeedbackStates returns every deck feedback state.
func AllDeckFeedbackStates() []DeckFeedbackState {
	return []DeckFeedbackState{
		DeckFeedbackStateFiled,
		DeckFeedbackStateModified,
		DeckFeedbackStateOpen,
	}
}

// Valid reports whether s is one of the closed list.
func (s DeckFeedbackState) Valid() bool { return inList(s, AllDeckFeedbackStates()) }

// GuestMessageAuthorKind is the author kind of a message in a guest view.
type GuestMessageAuthorKind string

// Guest message author kinds.
const (
	GuestMessageAuthorAgent  GuestMessageAuthorKind = "agent"
	GuestMessageAuthorGuest  GuestMessageAuthorKind = "guest"
	GuestMessageAuthorHuman  GuestMessageAuthorKind = "human"
	GuestMessageAuthorSystem GuestMessageAuthorKind = "system"
)

// AllGuestMessageAuthorKinds returns every guest message author kind.
func AllGuestMessageAuthorKinds() []GuestMessageAuthorKind {
	return []GuestMessageAuthorKind{
		GuestMessageAuthorAgent,
		GuestMessageAuthorGuest,
		GuestMessageAuthorHuman,
		GuestMessageAuthorSystem,
	}
}

// Valid reports whether k is one of the closed list.
func (k GuestMessageAuthorKind) Valid() bool { return inList(k, AllGuestMessageAuthorKinds()) }

// AttachmentPreviewState is the state of an attachment preview response.
type AttachmentPreviewState string

// Attachment preview states.
const (
	AttachmentPreviewStateReady       AttachmentPreviewState = "ready"
	AttachmentPreviewStateUnavailable AttachmentPreviewState = "unavailable"
)

// AllAttachmentPreviewStates returns every attachment preview state.
func AllAttachmentPreviewStates() []AttachmentPreviewState {
	return []AttachmentPreviewState{AttachmentPreviewStateReady, AttachmentPreviewStateUnavailable}
}

// Valid reports whether s is one of the closed list.
func (s AttachmentPreviewState) Valid() bool { return inList(s, AllAttachmentPreviewStates()) }

// AttachmentPreviewKind is the kind of an attachment preview response.
type AttachmentPreviewKind string

// Attachment preview kinds.
const (
	AttachmentPreviewKindImage AttachmentPreviewKind = "image"
	AttachmentPreviewKindPDF   AttachmentPreviewKind = "pdf"
	AttachmentPreviewKindVideo AttachmentPreviewKind = "video"
	AttachmentPreviewKindZip   AttachmentPreviewKind = "zip"
)

// AllAttachmentPreviewKinds returns every attachment preview kind.
func AllAttachmentPreviewKinds() []AttachmentPreviewKind {
	return []AttachmentPreviewKind{
		AttachmentPreviewKindImage, AttachmentPreviewKindPDF,
		AttachmentPreviewKindVideo, AttachmentPreviewKindZip,
	}
}

// Valid reports whether k is one of the closed list.
func (k AttachmentPreviewKind) Valid() bool { return inList(k, AllAttachmentPreviewKinds()) }

// DeckState aliases apiv3.DeckState.
type DeckState = apiv3.DeckState

// Deck states.
const (
	DeckStateDraft    = apiv3.DeckStateDraft
	DeckStateReady    = apiv3.DeckStateReady
	DeckStateReviewed = apiv3.DeckStateReviewed
)

// AllDeckStates returns every deck state.
func AllDeckStates() []DeckState { return apiv3.AllDeckStates() }

// DeckTurn aliases apiv3.DeckTurn.
type DeckTurn = apiv3.DeckTurn

// Deck turns.
const (
	DeckTurnHuman = apiv3.DeckTurnHuman
	DeckTurnAgent = apiv3.DeckTurnAgent
	DeckTurnNone  = apiv3.DeckTurnNone
)

// DeckWarning aliases apiv3.DeckWarning.
type DeckWarning = apiv3.DeckWarning

// DeckWarningCode aliases apiv3.DeckWarningCode.
type DeckWarningCode = apiv3.DeckWarningCode

// Deck warning codes.
const (
	DeckWarningNoQuestion           = apiv3.DeckWarningNoQuestion
	DeckWarningNoRecommendation     = apiv3.DeckWarningNoRecommendation
	DeckWarningQuestionNotShown     = apiv3.DeckWarningQuestionNotShown
	DeckWarningNoPanelTitle         = apiv3.DeckWarningNoPanelTitle
	DeckWarningQuestionsWithoutFile = apiv3.DeckWarningQuestionsWithoutFile
	DeckWarningNextVersionInDraft   = apiv3.DeckWarningNextVersionInDraft
)

// HumanReadState aliases apiv3.HumanReadState.
type HumanReadState = apiv3.HumanReadState

// Human read states.
const (
	HumanReadStateNew   = apiv3.HumanReadStateNew
	HumanReadStateOpen  = apiv3.HumanReadStateOpen
	HumanReadStateFiled = apiv3.HumanReadStateFiled
)

// AllHumanReadStates returns every human read state.
func AllHumanReadStates() []HumanReadState { return apiv3.AllHumanReadStates() }
