package content

import (
	"context"
	"time"
)

// BlockPanel is the locked panel a block belongs to.
type BlockPanel struct {
	ID         int64
	Status     *string
	ChoicesRaw []byte
}

// BlockPanelRepository persists the verdict and the archive state of the
// contents of a panel, within a caller transaction.
type BlockPanelRepository interface {
	LockBlockPanel(ctx context.Context, contentID int64) (BlockPanel, error)
	ReopenBlockPanel(ctx context.Context, panelID int64, status *string, agentID int64, sessionID *int64, now time.Time) error
	ArchivePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, now time.Time) error
	RestorePanelContents(ctx context.Context, panelID, agentID int64, sessionID *int64, archivedAt, now time.Time) error
}

// BlockArchiveState is the locked state of the block an archive or a restore acts on.
type BlockArchiveState struct {
	Version       int
	Position      int
	Archived      *time.Time
	PanelArchived bool
	DeckArchived  *time.Time
	DeckRound     int
	Content       *string
	AttachmentID  *int64
	Caption       *string
	Status        *string
}

// BlockArchiveRepository persists the archive and the restore of a block.
type BlockArchiveRepository interface {
	LockArchivedBlockDeck(ctx context.Context, threadID, blockID int64) (LockedBlockDeck, error)
	LoadBlockArchiveState(ctx context.Context, blockID int64) (BlockArchiveState, error)
	UpdateBlockArchiveState(ctx context.Context, blockID int64, archivedAt *time.Time, archivedBy *int64, version int, agentID int64, sessionID *int64, now time.Time) error
	InsertBlockArchiveVersion(ctx context.Context, blockID int64, version, round int, operation string, st BlockArchiveState, archive bool, agentID int64, sessionID *int64, now time.Time) error
}

// ProposalAcceptTarget is what accepting a proposal reads under lock.
type ProposalAcceptTarget struct {
	DeckID       int64
	BlockID      int64
	ThreadID     int64
	Operation    string
	Content      *string
	Caption      *string
	VersionBase  int
	State        string
	BlockOwner   int64
	BlockType    string
	BlockVersion int
	BlockPos     int
	BlockContent *string
	BlockAttach  *int64
	BlockCaption *string
	BlockStatus  *string
	BlockArchive *time.Time
	DeckArchived *time.Time
}

// AcceptedBlockWrite is the block row once the proposal is applied.
type AcceptedBlockWrite struct {
	BlockID      int64
	Version      int
	Content      *string
	Caption      *string
	Status       *string
	ArchivedAt   *time.Time
	ArchivedBy   *int64
	ActorAgentID int64
	SessionID    *int64
	At           time.Time
}

// ProposalAcceptRepository persists the acceptance of a proposal.
type ProposalAcceptRepository interface {
	LockProposalDeck(ctx context.Context, threadID, proposalID int64) (LockedBlockDeck, error)
	LoadProposalAcceptTarget(ctx context.Context, proposalID int64) (ProposalAcceptTarget, error)
	ApplyAcceptedProposalToBlock(ctx context.Context, w AcceptedBlockWrite) error
	InsertAcceptedProposalVersion(ctx context.Context, w AcceptedBlockWrite, t ProposalAcceptTarget, proposalID int64) error
	MarkProposalAccepted(ctx context.Context, proposalID int64, w AcceptedBlockWrite) error
}

// BlockEditRow is the locked block and the deck around it.
type BlockEditRow struct {
	DeckState     string
	DeckRound     int
	DeckNature    string
	DeckChoiceRaw []byte
	DeckAudience  string
	DeckArchived  *time.Time
	BlockType     string
	Version       int
	Position      int
	Archived      *time.Time
	Content       *string
	AttachmentID  *int64
	Caption       *string
	Status        *string
	UpdatedAt     time.Time
	UpdatedBy     string
	UpdatedOn     string
	ChoicesRaw    []byte
	PanelID       *int64
	Recommended   *int
}

// BlockEditUpdate is what a block edit writes to the block.
type BlockEditUpdate struct {
	BlockID      int64
	Content      *string
	AttachmentID *int64
	Caption      *string
	Version      int
	Status       *string
	AgentID      int64
	SessionID    *int64
	At           time.Time
	ChoicesRaw   []byte
	Recommended  *int
}

// BlockEditReadRepository locks and reads the block state required before
// applying a block edit.
type BlockEditReadRepository interface {
	LockBlockDeckForEdit(ctx context.Context, threadID, blockID int64) (LockedBlockDeck, error)
	LoadBlockEditRow(ctx context.Context, blockID int64) (BlockEditRow, error)
	BlockAttachmentVisible(ctx context.Context, attachmentID, threadID int64) (bool, error)
}

// BlockEditWriteRepository persists the mutations of a block edit.
type BlockEditWriteRepository interface {
	UpdateBlockEdit(ctx context.Context, u BlockEditUpdate) error
	InsertBlockEditVersion(ctx context.Context, u BlockEditUpdate, round, position int, archived bool) error
	SetBlockBeside(ctx context.Context, blockID int64, beside bool) error
}
