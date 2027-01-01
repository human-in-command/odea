package domain

import "odea/shared/apiv3"

type RemarkAnchorState = apiv3.RemarkAnchorState

func AllRemarkAnchorStates() []RemarkAnchorState { return apiv3.AllRemarkAnchorStates() }

type BlockVersionOperation = apiv3.BlockVersionOperation

const (
	BlockVersionAdd     = "add"
	BlockVersionEdit    = "edit"
	BlockVersionMove    = "move"
	BlockVersionArchive = "archive"
	BlockVersionStatus  = "status"
	BlockVersionRestore = "restore"
)

func AllBlockVersionOperations() []BlockVersionOperation {
	return apiv3.AllBlockVersionOperations()
}

type HumanSecretState string

const (
	HumanSecretStateAvailable = "available"
	HumanSecretStateConsumed  = "consumed"
	HumanSecretStateDestroyed = "destroyed"
	HumanSecretStateExpired   = "expired"
)

func AllHumanSecretStates() []HumanSecretState {
	return []HumanSecretState{
		HumanSecretStateAvailable,
		HumanSecretStateConsumed,
		HumanSecretStateDestroyed,
		HumanSecretStateExpired,
	}
}

func (s HumanSecretState) Valid() bool { return inList(s, AllHumanSecretStates()) }

// It is distinct from HumanSecretState, which is the database-side lifecycle.
type MessageSecretState string

const (
	MessageSecretStatePending = "pending"
	MessageSecretStateErased  = "erased"
)

func AllMessageSecretStates() []MessageSecretState {
	return []MessageSecretState{
		MessageSecretStatePending,
		MessageSecretStateErased,
	}
}

func (s MessageSecretState) Valid() bool { return inList(s, AllMessageSecretStates()) }

type GatewayPermission = apiv3.GatewayPermission

type GatewayHistoryScope = apiv3.GatewayHistoryScope

const (
	GatewayHistoryScopeAll           = "all"
	GatewayHistoryScopeSinceCreation = "since_creation"
)

type GatewayProposalAction = apiv3.GatewayProposalAction

type GatewayProposalWireState = apiv3.GatewayProposalWireState

const (
	GatewayProposalWirePending  = "pending_approval"
	GatewayProposalWireApproved = "approved"
	GatewayProposalWireRejected = "rejected"
)

func AllGatewayProposalWireStates() []GatewayProposalWireState {
	return apiv3.AllGatewayProposalWireStates()
}

type GatewayState = apiv3.GatewayState

const (
	GatewayStateActive     = apiv3.GatewayStateActive
	GatewayStateExpired    = apiv3.GatewayStateExpired
	GatewayStateRevoked    = apiv3.GatewayStateRevoked
	GatewayStateToActivate = apiv3.GatewayStateToActivate
)

func AllGatewayStates() []GatewayState { return apiv3.AllGatewayStates() }

type ForYouItemState string

const (
	ForYouItemStateNew      ForYouItemState = "new"
	ForYouItemStateModified ForYouItemState = "modified"
	ForYouItemStateFiled    ForYouItemState = "filed"
	ForYouItemStateOpen     ForYouItemState = "open"
)

func AllForYouItemStates() []ForYouItemState {
	return []ForYouItemState{
		ForYouItemStateNew,
		ForYouItemStateModified,
		ForYouItemStateFiled,
		ForYouItemStateOpen,
	}
}

func (s ForYouItemState) Valid() bool { return inList(s, AllForYouItemStates()) }

type DeckAccessMode = apiv3.DeckAccessMode

type BlockType = apiv3.BlockType

const (
	BlockTypeAttachment = apiv3.BlockTypeAttachment
	BlockTypeSection    = apiv3.BlockTypeSection
	BlockTypeText       = apiv3.BlockTypeText
)

type DeckNature = apiv3.DeckNature

const (
	DeckNatureDecide = apiv3.DeckNatureDecide
	DeckNatureRead   = apiv3.DeckNatureRead
)

type DeckAudience string

const (
	DeckAudienceHuman  = "human"
	DeckAudienceAgents = "agents"
)

func AllDeckAudiences() []DeckAudience {
	return []DeckAudience{DeckAudienceHuman, DeckAudienceAgents}
}

func (a DeckAudience) Valid() bool { return inList(a, AllDeckAudiences()) }

type DeckInboxComment string

const (
	DeckInboxCommentAutomatic = "automatic"
	DeckInboxCommentDecided   = "decided"
	DeckInboxCommentRead      = "read"
	DeckInboxCommentUnopened  = "unopened"
)

func AllDeckInboxComments() []DeckInboxComment {
	return []DeckInboxComment{
		DeckInboxCommentAutomatic,
		DeckInboxCommentDecided,
		DeckInboxCommentRead,
		DeckInboxCommentUnopened,
	}
}

func (c DeckInboxComment) Valid() bool { return inList(c, AllDeckInboxComments()) }

type ProposalOperation string

const (
	ProposalOperationEdit    = "edit"
	ProposalOperationArchive = "archive"
)

func AllProposalOperations() []ProposalOperation {
	return []ProposalOperation{ProposalOperationEdit, ProposalOperationArchive}
}

func (o ProposalOperation) Valid() bool { return inList(o, AllProposalOperations()) }

type ProposalState string

const (
	ProposalStateOpen      = "open"
	ProposalStateAccepted  = "accepted"
	ProposalStateRejected  = "rejected"
	ProposalStateWithdrawn = "withdrawn"
)

func AllProposalStates() []ProposalState {
	return []ProposalState{
		ProposalStateOpen,
		ProposalStateAccepted,
		ProposalStateRejected,
		ProposalStateWithdrawn,
	}
}

func (s ProposalState) Valid() bool { return inList(s, AllProposalStates()) }

type DocumentAudience = apiv3.DocumentAudience

const (
	DocumentAudienceAgents = apiv3.DocumentAudienceAgents
	DocumentAudienceHuman  = apiv3.DocumentAudienceHuman
)

type DeckFeedbackAction string

const (
	DeckFeedbackActionSend     DeckFeedbackAction = "send"
	DeckFeedbackActionValidate DeckFeedbackAction = "validate"
)

func AllDeckFeedbackActions() []DeckFeedbackAction {
	return []DeckFeedbackAction{DeckFeedbackActionSend, DeckFeedbackActionValidate}
}

func (a DeckFeedbackAction) Valid() bool { return inList(a, AllDeckFeedbackActions()) }

type DeckFeedbackComment string

const (
	DeckFeedbackCommentAutomatic DeckFeedbackComment = "automatic"
	DeckFeedbackCommentDecided   DeckFeedbackComment = "decided"
	DeckFeedbackCommentRead      DeckFeedbackComment = "read"
	DeckFeedbackCommentUnopened  DeckFeedbackComment = "unopened"
)

func AllDeckFeedbackComments() []DeckFeedbackComment {
	return []DeckFeedbackComment{
		DeckFeedbackCommentAutomatic,
		DeckFeedbackCommentDecided,
		DeckFeedbackCommentRead,
		DeckFeedbackCommentUnopened,
	}
}

func (c DeckFeedbackComment) Valid() bool { return inList(c, AllDeckFeedbackComments()) }

type DeckFeedbackState string

const (
	DeckFeedbackStateFiled    DeckFeedbackState = "filed"
	DeckFeedbackStateModified DeckFeedbackState = "modified"
	DeckFeedbackStateOpen     DeckFeedbackState = "open"
)

func AllDeckFeedbackStates() []DeckFeedbackState {
	return []DeckFeedbackState{
		DeckFeedbackStateFiled,
		DeckFeedbackStateModified,
		DeckFeedbackStateOpen,
	}
}

func (s DeckFeedbackState) Valid() bool { return inList(s, AllDeckFeedbackStates()) }

type GuestMessageAuthorKind string

const (
	GuestMessageAuthorAgent  GuestMessageAuthorKind = "agent"
	GuestMessageAuthorGuest  GuestMessageAuthorKind = "guest"
	GuestMessageAuthorHuman  GuestMessageAuthorKind = "human"
	GuestMessageAuthorSystem GuestMessageAuthorKind = "system"
)

func AllGuestMessageAuthorKinds() []GuestMessageAuthorKind {
	return []GuestMessageAuthorKind{
		GuestMessageAuthorAgent,
		GuestMessageAuthorGuest,
		GuestMessageAuthorHuman,
		GuestMessageAuthorSystem,
	}
}

func (k GuestMessageAuthorKind) Valid() bool { return inList(k, AllGuestMessageAuthorKinds()) }

type AttachmentPreviewState string

const (
	AttachmentPreviewStateReady       AttachmentPreviewState = "ready"
	AttachmentPreviewStateUnavailable AttachmentPreviewState = "unavailable"
)

func AllAttachmentPreviewStates() []AttachmentPreviewState {
	return []AttachmentPreviewState{AttachmentPreviewStateReady, AttachmentPreviewStateUnavailable}
}

func (s AttachmentPreviewState) Valid() bool { return inList(s, AllAttachmentPreviewStates()) }

type AttachmentPreviewKind string

const (
	AttachmentPreviewKindImage AttachmentPreviewKind = "image"
	AttachmentPreviewKindPDF   AttachmentPreviewKind = "pdf"
	AttachmentPreviewKindVideo AttachmentPreviewKind = "video"
	AttachmentPreviewKindZip   AttachmentPreviewKind = "zip"
)

func AllAttachmentPreviewKinds() []AttachmentPreviewKind {
	return []AttachmentPreviewKind{
		AttachmentPreviewKindImage, AttachmentPreviewKindPDF,
		AttachmentPreviewKindVideo, AttachmentPreviewKindZip,
	}
}

func (k AttachmentPreviewKind) Valid() bool { return inList(k, AllAttachmentPreviewKinds()) }

type DeckState = apiv3.DeckState

const (
	DeckStateDraft    = apiv3.DeckStateDraft
	DeckStateReady    = apiv3.DeckStateReady
	DeckStateReviewed = apiv3.DeckStateReviewed
)

func AllDeckStates() []DeckState { return apiv3.AllDeckStates() }

type DeckTurn = apiv3.DeckTurn

const (
	DeckTurnHuman = apiv3.DeckTurnHuman
	DeckTurnAgent = apiv3.DeckTurnAgent
	DeckTurnNone  = apiv3.DeckTurnNone
)

type DeckWarning = apiv3.DeckWarning

type DeckWarningCode = apiv3.DeckWarningCode

const (
	DeckWarningNoQuestion           = apiv3.DeckWarningNoQuestion
	DeckWarningNoRecommendation     = apiv3.DeckWarningNoRecommendation
	DeckWarningQuestionNotShown     = apiv3.DeckWarningQuestionNotShown
	DeckWarningNoPanelTitle         = apiv3.DeckWarningNoPanelTitle
	DeckWarningQuestionsWithoutFile = apiv3.DeckWarningQuestionsWithoutFile
	DeckWarningNextVersionInDraft   = apiv3.DeckWarningNextVersionInDraft
	DeckWarningPanelBeingWritten    = apiv3.DeckWarningPanelBeingWritten
	DeckWarningNotDocumentOwner     = apiv3.DeckWarningNotDocumentOwner
)

type HumanReadState = apiv3.HumanReadState

const (
	HumanReadStateNew   = apiv3.HumanReadStateNew
	HumanReadStateOpen  = apiv3.HumanReadStateOpen
	HumanReadStateFiled = apiv3.HumanReadStateFiled
)

func AllHumanReadStates() []HumanReadState { return apiv3.AllHumanReadStates() }
