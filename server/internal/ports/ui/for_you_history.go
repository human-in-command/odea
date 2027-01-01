package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIForYouHistoryKey struct {
	RequestID int64
	ThreadID  int64
}

type UIForYouHistoryRow struct {
	UIPendingRequest
	Waiting        bool
	AnswerOptions  []int
	AnswerText     string
	AnsweredAt     *time.Time
	AnsweredByName string
	WithdrawnAt    *time.Time
	WithdrawnBy    string
	ThreadClosedAt *time.Time
	// AutoStatus is empty when the question has no automatic answer.
	AutoStatus        string
	AutoOption        *int
	AutoSentAt        *time.Time
	AutoCorrectedAt   *time.Time
	CorrectionMessage string
}

type UIForYouHistoryEntryRow struct {
	Kind               domain.ForYouHistoryKind
	ID                 int64
	Outcome            domain.ForYouHistoryOutcome
	SubState           string
	Title              string
	Summary            string
	Detail             string
	ActorHandle        string
	ActorAgentType     string
	ActorExternal      bool
	ActorPublicNameSrc string
	ActorOwnerName     string
	ActorRef           string
	ActorSessionCode   *string
	ActorSessionRole   *string
	ActorRepo          *string
	DecidedBy          string
	DecidedByMe        bool
	MachineID          *int64
	MachineName        string
	Tool               string
	ThreadID           *int64
	ThreadSubject      string
	SessionID          *int64
	StructureID        *int64
	Gesture            domain.CrewChangeGesture
	RepositoryID       *int64
	RepositoryKey      string
	Spaces             []string
	AllSpaces          bool
	DeckRound          *int
	DeckBlocksTotal    int
	DeckBlocksDecided  int
	BaseVersion        *int
	NewVersion         *int
	DurationH          *int
	Setting            domain.SubscriptionSettingName
	ValueBefore        string
	Value              string
	UserCode           string
	RequestedIP        string
	ColorSlot          *int
	ColorHex           string
	CreatedAt          time.Time
	DecidedAt          time.Time
}

type UIForYouHistoryRepository interface {
	// Strictly on one side of from: the older questions newest first, or the newer ones oldest first.
	ListForYouHistoryKeys(ctx context.Context, userID, from int64, newer bool, limit int) ([]UIForYouHistoryKey, error)
	ListForYouHistoryRows(ctx context.Context, userID int64, requestIDs []int64, now time.Time) ([]UIForYouHistoryRow, error)
	ListForYouHistoryEntries(ctx context.Context, userID int64, limit int, now time.Time) ([]UIForYouHistoryEntryRow, error)
}
