package domain

// Closed lists of the document objects: blocks and their remarks. Same rules as
// the messaging lists: untyped constants, X(s) for a stored value, Valid for input.

// RemarkAnchorState tells whether the passage a remark is anchored on still reads
// the same in its block (computed, never stored).
type RemarkAnchorState string

// AllRemarkAnchorStates returns every remark anchor state.
func AllRemarkAnchorStates() []RemarkAnchorState {
	return []RemarkAnchorState{AnchorStateIntact, AnchorStateFound, AnchorStateModified}
}

// Valid reports whether s is one of the closed list.
func (s RemarkAnchorState) Valid() bool { return inList(s, AllRemarkAnchorStates()) }

// BlockVersionOperation is the change a block version records
// (block_versions.operation).
type BlockVersionOperation string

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
	return []BlockVersionOperation{
		BlockVersionAdd, BlockVersionEdit, BlockVersionMove,
		BlockVersionArchive, BlockVersionStatus, BlockVersionRestore,
	}
}

// Valid reports whether o is one of the closed list.
func (o BlockVersionOperation) Valid() bool { return inList(o, AllBlockVersionOperations()) }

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

// GatewayPermission is the capability mode of a guest gateway.
type GatewayPermission string

// AllGatewayPermissions returns every gateway permission mode.
func AllGatewayPermissions() []GatewayPermission {
	return []GatewayPermission{
		GatewayPermissionReadWrite,
		GatewayPermissionReadOnly,
		GatewayPermissionWriteOnly,
		GatewayPermissionReadAsk,
	}
}

// Valid reports whether p is one of the closed list.
func (p GatewayPermission) Valid() bool { return inList(p, AllGatewayPermissions()) }

// GatewayHistoryScope describes whether prior thread history is visible through
// a guest gateway.
type GatewayHistoryScope string

// Gateway history scopes.
const (
	GatewayHistoryScopeAll           = "all"
	GatewayHistoryScopeSinceCreation = "since_creation"
)

// AllGatewayHistoryScopes returns every gateway history scope.
func AllGatewayHistoryScopes() []GatewayHistoryScope {
	return []GatewayHistoryScope{GatewayHistoryScopeAll, GatewayHistoryScopeSinceCreation}
}

// Valid reports whether s is one of the closed list.
func (s GatewayHistoryScope) Valid() bool { return inList(s, AllGatewayHistoryScopes()) }

// GatewayProposalAction is the action requested by a gateway proposal
// (gateway_proposals.action).
type GatewayProposalAction string

// AllGatewayProposalActions returns every gateway proposal action.
func AllGatewayProposalActions() []GatewayProposalAction {
	return []GatewayProposalAction{
		GatewayProposalActionCreate,
		GatewayProposalActionRearm,
		GatewayProposalActionExtend,
		GatewayProposalActionRevoke,
	}
}

// Valid reports whether a is one of the closed list.
func (a GatewayProposalAction) Valid() bool { return inList(a, AllGatewayProposalActions()) }

// GatewayProposalWireState is the wire state of a gateway proposal response:
// a stored "pending" proposal is emitted as "pending_approval".
type GatewayProposalWireState string

// Gateway proposal wire states.
const (
	GatewayProposalWirePending  = "pending_approval"
	GatewayProposalWireApproved = "approved"
	GatewayProposalWireRejected = "rejected"
)

// AllGatewayProposalWireStates returns every gateway proposal wire state.
func AllGatewayProposalWireStates() []GatewayProposalWireState {
	return []GatewayProposalWireState{
		GatewayProposalWirePending,
		GatewayProposalWireApproved,
		GatewayProposalWireRejected,
	}
}

// Valid reports whether s is one of the closed list.
func (s GatewayProposalWireState) Valid() bool { return inList(s, AllGatewayProposalWireStates()) }

// GatewayState is the lifecycle state of a guest gateway.
type GatewayState string

// Gateway lifecycle states.
const (
	GatewayStateActive     GatewayState = "active"
	GatewayStateExpired    GatewayState = "expired"
	GatewayStateRevoked    GatewayState = "revoked"
	GatewayStateToActivate GatewayState = "to_activate"
)

// AllGatewayStates returns every gateway lifecycle state.
func AllGatewayStates() []GatewayState {
	return []GatewayState{
		GatewayStateActive,
		GatewayStateExpired,
		GatewayStateRevoked,
		GatewayStateToActivate,
	}
}

// Valid reports whether s is one of the closed list.
func (s GatewayState) Valid() bool { return inList(s, AllGatewayStates()) }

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

// DeckAccessMode is the attachment access mode of a deck on a thread.
type DeckAccessMode string

// AllDeckAccessModes returns every deck attachment access mode.
func AllDeckAccessModes() []DeckAccessMode {
	return []DeckAccessMode{DeckAccessModeEdit, DeckAccessModeRead}
}

// Valid reports whether m is one of the closed list.
func (m DeckAccessMode) Valid() bool { return inList(m, AllDeckAccessModes()) }

// BlockType is the kind of a deck block.
type BlockType string

// Block types.
const (
	BlockTypeAttachment BlockType = "attachment"
	BlockTypeSection    BlockType = "section"
	BlockTypeText       BlockType = "text"
)

// AllBlockTypes returns every block type.
func AllBlockTypes() []BlockType {
	return []BlockType{BlockTypeAttachment, BlockTypeSection, BlockTypeText}
}

// Valid reports whether t is one of the closed list.
func (t BlockType) Valid() bool { return inList(t, AllBlockTypes()) }

// DeckNature is whether a deck asks for a decision or only reading.
type DeckNature string

// Deck natures.
const (
	DeckNatureDecide DeckNature = "decide"
	DeckNatureRead   DeckNature = "read"
)

// AllDeckNatures returns every deck nature.
func AllDeckNatures() []DeckNature {
	return []DeckNature{DeckNatureDecide, DeckNatureRead}
}

// Valid reports whether n is one of the closed list.
func (n DeckNature) Valid() bool { return inList(n, AllDeckNatures()) }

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

// DocumentAudience is who a document or deck is aimed at.
type DocumentAudience string

// Document audiences.
const (
	DocumentAudienceAgents DocumentAudience = "agents"
	DocumentAudienceHuman  DocumentAudience = "human"
)

// AllDocumentAudiences returns every document audience.
func AllDocumentAudiences() []DocumentAudience {
	return []DocumentAudience{DocumentAudienceAgents, DocumentAudienceHuman}
}

// Valid reports whether a is one of the closed list.
func (a DocumentAudience) Valid() bool { return inList(a, AllDocumentAudiences()) }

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

// GatewayAllowedAction is an action name listed in a guest view's allowed list.
type GatewayAllowedAction string

// Gateway allowed actions.
const (
	GatewayAllowedRead            GatewayAllowedAction = "read"
	GatewayAllowedWrite           GatewayAllowedAction = "write"
	GatewayAllowedAsk             GatewayAllowedAction = "ask"
	GatewayAllowedWait            GatewayAllowedAction = "wait"
	GatewayAllowedDepositDocument GatewayAllowedAction = "deposit a document"
)

// AllGatewayAllowedActions returns every gateway allowed action.
func AllGatewayAllowedActions() []GatewayAllowedAction {
	return []GatewayAllowedAction{
		GatewayAllowedRead,
		GatewayAllowedWrite,
		GatewayAllowedAsk,
		GatewayAllowedWait,
		GatewayAllowedDepositDocument,
	}
}

// Valid reports whether a is one of the closed list.
func (a GatewayAllowedAction) Valid() bool { return inList(a, AllGatewayAllowedActions()) }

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

// DeckState is the lifecycle state of a deck.
type DeckState string

// Deck states.
const (
	DeckStateDraft DeckState = "draft"
	DeckStateReady DeckState = "ready"
)

// AllDeckStates returns every deck state.
func AllDeckStates() []DeckState { return []DeckState{DeckStateDraft, DeckStateReady} }

// Valid reports whether s is one of the closed list.
func (s DeckState) Valid() bool { return inList(s, AllDeckStates()) }

// HumanReadState is the human read state of a deck or document.
type HumanReadState string

// Human read states.
const (
	HumanReadStateNew   HumanReadState = "new"
	HumanReadStateOpen  HumanReadState = "open"
	HumanReadStateFiled HumanReadState = "filed"
)

// AllHumanReadStates returns every human read state.
func AllHumanReadStates() []HumanReadState {
	return []HumanReadState{HumanReadStateNew, HumanReadStateOpen, HumanReadStateFiled}
}

// Valid reports whether s is one of the closed list.
func (s HumanReadState) Valid() bool { return inList(s, AllHumanReadStates()) }

// ProjectStatus is the lifecycle status of a project (repositories.status).
type ProjectStatus string

// Project statuses.
const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusArchived ProjectStatus = "archived"
)

// AllProjectStatuses returns every project status.
func AllProjectStatuses() []ProjectStatus {
	return []ProjectStatus{ProjectStatusActive, ProjectStatusArchived}
}

// Valid reports whether s is one of the closed list.
func (s ProjectStatus) Valid() bool { return inList(s, AllProjectStatuses()) }

// DriftKind is the kind of a collector-reported repository drift.
type DriftKind string

// Drift kinds.
const (
	DriftKindSystemdUnit  DriftKind = "systemd_unit"
	DriftKindTimer        DriftKind = "timer"
	DriftKindK3sNamespace DriftKind = "k3s_namespace"
	DriftKindPort         DriftKind = "port"
	DriftKindDomain       DriftKind = "domain"
	DriftKindOther        DriftKind = "other"
)

// AllDriftKinds returns every drift kind.
func AllDriftKinds() []DriftKind {
	return []DriftKind{
		DriftKindSystemdUnit, DriftKindTimer, DriftKindK3sNamespace,
		DriftKindPort, DriftKindDomain, DriftKindOther,
	}
}

// Valid reports whether k is one of the closed list.
func (k DriftKind) Valid() bool { return inList(k, AllDriftKinds()) }

// RepositoryAlertKind is the kind of a repository sheet review alert.
type RepositoryAlertKind string

// Repository alert kinds.
const (
	RepositoryAlertKindDisputeUnanswered    RepositoryAlertKind = "dispute_unanswered"
	RepositoryAlertKindHumanVersionModified RepositoryAlertKind = "human_version_modified"
	RepositoryAlertKindConflictingEdits     RepositoryAlertKind = "conflicting_edits"
)

// AllRepositoryAlertKinds returns every repository alert kind.
func AllRepositoryAlertKinds() []RepositoryAlertKind {
	return []RepositoryAlertKind{
		RepositoryAlertKindDisputeUnanswered,
		RepositoryAlertKindHumanVersionModified,
		RepositoryAlertKindConflictingEdits,
	}
}

// Valid reports whether k is one of the closed list.
func (k RepositoryAlertKind) Valid() bool { return inList(k, AllRepositoryAlertKinds()) }

// PreflightIssueKind is the kind of a sheet pre-flight issue.
type PreflightIssueKind string

// Pre-flight issue kinds.
const (
	PreflightIssueKindAgentHandle     PreflightIssueKind = "agent_handle"
	PreflightIssueKindOtherRepository PreflightIssueKind = "other_repository"
	PreflightIssueKindRepositoryKey   PreflightIssueKind = "repository_key"
	PreflightIssueKindForgeHost       PreflightIssueKind = "forge_host"
	PreflightIssueKindMachineName     PreflightIssueKind = "machine_name"
	PreflightIssueKindIPAddress       PreflightIssueKind = "ip_address"
	PreflightIssueKindPort            PreflightIssueKind = "port"
	PreflightIssueKindPath            PreflightIssueKind = "path"
	PreflightIssueKindDomain          PreflightIssueKind = "domain"
)

// AllPreflightIssueKinds returns every pre-flight issue kind.
func AllPreflightIssueKinds() []PreflightIssueKind {
	return []PreflightIssueKind{
		PreflightIssueKindAgentHandle, PreflightIssueKindOtherRepository,
		PreflightIssueKindRepositoryKey, PreflightIssueKindForgeHost,
		PreflightIssueKindMachineName, PreflightIssueKindIPAddress,
		PreflightIssueKindPort, PreflightIssueKindPath, PreflightIssueKindDomain,
	}
}

// Valid reports whether k is one of the closed list.
func (k PreflightIssueKind) Valid() bool { return inList(k, AllPreflightIssueKinds()) }

// MachineKind is the kind of a machine (machines.kind).
type MachineKind string

// Machine kinds.
const (
	MachineKindMachine     MachineKind = "machine"
	MachineKindApplication MachineKind = "application"
)

// AllMachineKinds returns every machine kind.
func AllMachineKinds() []MachineKind {
	return []MachineKind{MachineKindMachine, MachineKindApplication}
}

// Valid reports whether k is one of the closed list.
func (k MachineKind) Valid() bool { return inList(k, AllMachineKinds()) }

// SheetAuthorKind is the author kind of a repository sheet version.
type SheetAuthorKind string

// Sheet author kinds.
const (
	SheetAuthorKindHuman SheetAuthorKind = "human"
	SheetAuthorKindAgent SheetAuthorKind = "agent"
)

// AllSheetAuthorKinds returns every sheet author kind.
func AllSheetAuthorKinds() []SheetAuthorKind {
	return []SheetAuthorKind{SheetAuthorKindHuman, SheetAuthorKindAgent}
}

// Valid reports whether k is one of the closed list.
func (k SheetAuthorKind) Valid() bool { return inList(k, AllSheetAuthorKinds()) }

// ThreadSheetState is the state of a repository sheet within a thread.
type ThreadSheetState string

// Thread sheet states.
const (
	ThreadSheetStateNotShowable ThreadSheetState = "not_showable"
	ThreadSheetStateHidden      ThreadSheetState = "hidden"
	ThreadSheetStateApproved    ThreadSheetState = "approved"
	ThreadSheetStatePending     ThreadSheetState = "pending"
)

// AllThreadSheetStates returns every thread sheet state.
func AllThreadSheetStates() []ThreadSheetState {
	return []ThreadSheetState{
		ThreadSheetStateNotShowable, ThreadSheetStateHidden,
		ThreadSheetStateApproved, ThreadSheetStatePending,
	}
}

// Valid reports whether s is one of the closed list.
func (s ThreadSheetState) Valid() bool { return inList(s, AllThreadSheetStates()) }
