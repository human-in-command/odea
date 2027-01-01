package apiv3

// RemarkAnchorState tells whether the passage a remark is anchored on still reads
// the same in its block (computed, never stored).
type RemarkAnchorState string

const (
	RemarkAnchorStateIntact   RemarkAnchorState = "intact"
	RemarkAnchorStateFound    RemarkAnchorState = "found"
	RemarkAnchorStateModified RemarkAnchorState = "modified"
)

func AllRemarkAnchorStates() []RemarkAnchorState {
	return []RemarkAnchorState{
		RemarkAnchorStateIntact,
		RemarkAnchorStateFound,
		RemarkAnchorStateModified,
	}
}

func (s RemarkAnchorState) Valid() bool {
	switch s {
	case RemarkAnchorStateIntact, RemarkAnchorStateFound, RemarkAnchorStateModified:
		return true
	default:
		return false
	}
}

// BlockType is the kind of a deck block.
type BlockType string

const (
	BlockTypeAttachment BlockType = "attachment"
	BlockTypeSection    BlockType = "section"
	BlockTypeText       BlockType = "text"
)

func AllBlockTypes() []BlockType {
	return []BlockType{BlockTypeAttachment, BlockTypeSection, BlockTypeText}
}

func (t BlockType) Valid() bool {
	switch t {
	case BlockTypeAttachment, BlockTypeSection, BlockTypeText:
		return true
	default:
		return false
	}
}

// BlockVersionOperation is the change a block version records
// (block_versions.operation).
type BlockVersionOperation string

const (
	BlockVersionAdd     BlockVersionOperation = "add"
	BlockVersionEdit    BlockVersionOperation = "edit"
	BlockVersionMove    BlockVersionOperation = "move"
	BlockVersionArchive BlockVersionOperation = "archive"
	BlockVersionStatus  BlockVersionOperation = "status"
	BlockVersionRestore BlockVersionOperation = "restore"
)

func AllBlockVersionOperations() []BlockVersionOperation {
	return []BlockVersionOperation{
		BlockVersionAdd,
		BlockVersionEdit,
		BlockVersionMove,
		BlockVersionArchive,
		BlockVersionStatus,
		BlockVersionRestore,
	}
}

func (o BlockVersionOperation) Valid() bool {
	switch o {
	case BlockVersionAdd,
		BlockVersionEdit,
		BlockVersionMove,
		BlockVersionArchive,
		BlockVersionStatus,
		BlockVersionRestore:
		return true
	default:
		return false
	}
}

// DeckNature is whether a deck asks for a decision or only reading.
type DeckNature string

const (
	DeckNatureDecide DeckNature = "decide"
	DeckNatureRead   DeckNature = "read"
)

func AllDeckNatures() []DeckNature {
	return []DeckNature{DeckNatureDecide, DeckNatureRead}
}

func (n DeckNature) Valid() bool {
	switch n {
	case DeckNatureDecide, DeckNatureRead:
		return true
	default:
		return false
	}
}

// DeckState is the lifecycle state of a deck.
type DeckState string

const (
	DeckStateDraft    DeckState = "draft"
	DeckStateReady    DeckState = "ready"
	DeckStateReviewed DeckState = "reviewed"
)

func AllDeckStates() []DeckState {
	return []DeckState{DeckStateDraft, DeckStateReady, DeckStateReviewed}
}

func (s DeckState) Valid() bool {
	switch s {
	case DeckStateDraft, DeckStateReady, DeckStateReviewed:
		return true
	default:
		return false
	}
}

// DocumentAudience is who a document or deck is aimed at.
type DocumentAudience string

const (
	DocumentAudienceAgents DocumentAudience = "agents"
	DocumentAudienceHuman  DocumentAudience = "human"
)

func AllDocumentAudiences() []DocumentAudience {
	return []DocumentAudience{DocumentAudienceAgents, DocumentAudienceHuman}
}

func (a DocumentAudience) Valid() bool {
	switch a {
	case DocumentAudienceAgents, DocumentAudienceHuman:
		return true
	default:
		return false
	}
}

// HumanReadState is the human read state of a deck or document.
type HumanReadState string

const (
	HumanReadStateNew   HumanReadState = "new"
	HumanReadStateOpen  HumanReadState = "open"
	HumanReadStateFiled HumanReadState = "filed"
)

func AllHumanReadStates() []HumanReadState {
	return []HumanReadState{HumanReadStateNew, HumanReadStateOpen, HumanReadStateFiled}
}

func (s HumanReadState) Valid() bool {
	switch s {
	case HumanReadStateNew, HumanReadStateOpen, HumanReadStateFiled:
		return true
	default:
		return false
	}
}

// GatewayState is the lifecycle state of a guest gateway.
type GatewayState string

const (
	GatewayStateActive     GatewayState = "active"
	GatewayStateExpired    GatewayState = "expired"
	GatewayStateRevoked    GatewayState = "revoked"
	GatewayStateToActivate GatewayState = "to_activate"
)

func AllGatewayStates() []GatewayState {
	return []GatewayState{
		GatewayStateActive,
		GatewayStateExpired,
		GatewayStateRevoked,
		GatewayStateToActivate,
	}
}

func (s GatewayState) Valid() bool {
	switch s {
	case GatewayStateActive, GatewayStateExpired, GatewayStateRevoked, GatewayStateToActivate:
		return true
	default:
		return false
	}
}

// GatewayPermission is the capability mode of a guest gateway.
type GatewayPermission string

const (
	GatewayPermissionReadWrite GatewayPermission = "read_write"
	GatewayPermissionReadOnly  GatewayPermission = "read_only"
	GatewayPermissionWriteOnly GatewayPermission = "write_only"
	GatewayPermissionReadAsk   GatewayPermission = "read_ask"
)

func AllGatewayPermissions() []GatewayPermission {
	return []GatewayPermission{
		GatewayPermissionReadWrite,
		GatewayPermissionReadOnly,
		GatewayPermissionWriteOnly,
		GatewayPermissionReadAsk,
	}
}

func (p GatewayPermission) Valid() bool {
	switch p {
	case GatewayPermissionReadWrite,
		GatewayPermissionReadOnly,
		GatewayPermissionWriteOnly,
		GatewayPermissionReadAsk:
		return true
	default:
		return false
	}
}

// GatewayHistoryScope describes whether prior thread history is visible through
// a guest gateway.
type GatewayHistoryScope string

const (
	GatewayHistoryScopeAll           GatewayHistoryScope = "all"
	GatewayHistoryScopeSinceCreation GatewayHistoryScope = "since_creation"
)

func AllGatewayHistoryScopes() []GatewayHistoryScope {
	return []GatewayHistoryScope{GatewayHistoryScopeAll, GatewayHistoryScopeSinceCreation}
}

func (s GatewayHistoryScope) Valid() bool {
	switch s {
	case GatewayHistoryScopeAll, GatewayHistoryScopeSinceCreation:
		return true
	default:
		return false
	}
}

// GatewayProposalAction is the action requested by a gateway proposal
// (gateway_proposals.action).
type GatewayProposalAction string

const (
	GatewayProposalActionCreate GatewayProposalAction = "create"
	GatewayProposalActionRearm  GatewayProposalAction = "rearm"
	GatewayProposalActionExtend GatewayProposalAction = "extend"
	GatewayProposalActionRevoke GatewayProposalAction = "revoke"
)

func AllGatewayProposalActions() []GatewayProposalAction {
	return []GatewayProposalAction{
		GatewayProposalActionCreate,
		GatewayProposalActionRearm,
		GatewayProposalActionExtend,
		GatewayProposalActionRevoke,
	}
}

func (a GatewayProposalAction) Valid() bool {
	switch a {
	case GatewayProposalActionCreate,
		GatewayProposalActionRearm,
		GatewayProposalActionExtend,
		GatewayProposalActionRevoke:
		return true
	default:
		return false
	}
}

// GatewayProposalWireState is the wire state of a gateway proposal response:
// a stored "pending" proposal is emitted as "pending_approval".
type GatewayProposalWireState string

const (
	GatewayProposalWirePending  GatewayProposalWireState = "pending_approval"
	GatewayProposalWireApproved GatewayProposalWireState = "approved"
	GatewayProposalWireRejected GatewayProposalWireState = "rejected"
)

func AllGatewayProposalWireStates() []GatewayProposalWireState {
	return []GatewayProposalWireState{
		GatewayProposalWirePending,
		GatewayProposalWireApproved,
		GatewayProposalWireRejected,
	}
}

func (s GatewayProposalWireState) Valid() bool {
	switch s {
	case GatewayProposalWirePending, GatewayProposalWireApproved, GatewayProposalWireRejected:
		return true
	default:
		return false
	}
}

// DeckTurn says whose move a deck is waiting for. It is computed, never stored.
type DeckTurn string

const (
	DeckTurnHuman DeckTurn = "human"
	DeckTurnAgent DeckTurn = "agent"
	DeckTurnNone  DeckTurn = "none"
)

func AllDeckTurns() []DeckTurn {
	return []DeckTurn{DeckTurnHuman, DeckTurnAgent, DeckTurnNone}
}

func (t DeckTurn) Valid() bool {
	switch t {
	case DeckTurnHuman, DeckTurnAgent, DeckTurnNone:
		return true
	default:
		return false
	}
}

// DeckWarningCode names one warning the server attaches to a deck write.
type DeckWarningCode string

// The warnings of a deck write: they never refuse the call.
const (
	// DeckWarningNoQuestion: no longer emitted, kept in the public list until 2.0.
	DeckWarningNoQuestion           DeckWarningCode = "deck_without_question"
	DeckWarningNoRecommendation     DeckWarningCode = "panels_without_recommended"
	DeckWarningQuestionNotShown     DeckWarningCode = "deck_question_not_shown"
	DeckWarningNoPanelTitle         DeckWarningCode = "panels_without_title"
	DeckWarningQuestionsWithoutFile DeckWarningCode = "questions_without_file"
	DeckWarningNextVersionInDraft   DeckWarningCode = "next_version_in_draft"
	DeckWarningPanelBeingWritten    DeckWarningCode = "panel_being_written"
	DeckWarningNotDocumentOwner     DeckWarningCode = "not_document_owner"
)

func AllDeckWarningCodes() []DeckWarningCode {
	return []DeckWarningCode{
		DeckWarningNoQuestion, DeckWarningNoRecommendation,
		DeckWarningQuestionNotShown, DeckWarningNoPanelTitle, DeckWarningQuestionsWithoutFile,
		DeckWarningNextVersionInDraft, DeckWarningPanelBeingWritten, DeckWarningNotDocumentOwner,
	}
}

func (c DeckWarningCode) Valid() bool {
	switch c {
	case DeckWarningNoQuestion, DeckWarningNoRecommendation,
		DeckWarningQuestionNotShown, DeckWarningNoPanelTitle, DeckWarningQuestionsWithoutFile,
		DeckWarningNextVersionInDraft, DeckWarningPanelBeingWritten, DeckWarningNotDocumentOwner:
		return true
	default:
		return false
	}
}
