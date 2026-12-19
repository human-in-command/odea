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

// DeckNature is the review nature of a deck.
type DeckNature string

// Deck natures.
const (
	DeckNatureRead   = "read"
	DeckNatureDecide = "decide"
)

// AllDeckNatures returns every deck nature.
func AllDeckNatures() []DeckNature {
	return []DeckNature{DeckNatureRead, DeckNatureDecide}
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
