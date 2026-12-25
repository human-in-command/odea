package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIForYouHistoryKey places one question in the history: what the paging and
// the space filter read.
type UIForYouHistoryKey struct {
	RequestID int64
	ThreadID  int64
}

// UIForYouHistoryRow is one question of the history with what became of it.
type UIForYouHistoryRow struct {
	UIPendingRequest
	// Waiting is true while For You still waits for the person on this question.
	Waiting        bool
	AnswerOptions  []int
	AnswerText     string
	AnsweredAt     *time.Time
	AnsweredByName string
	WithdrawnAt    *time.Time
	WithdrawnBy    string
	ThreadClosedAt *time.Time
	// AutoStatus is empty when the question has no automatic answer.
	AutoStatus      string
	AutoOption      *int
	AutoSentAt      *time.Time
	AutoCorrectedAt *time.Time
	// CorrectionMessage is the text of the correction message, when there is one.
	CorrectionMessage string
}

// UIForYouHistoryEntryRow is one non-question decision in history.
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
	MachineID          *int64
	MachineName        string
	Tool               string
	ThreadID           *int64
	ThreadSubject      string
	SessionID          *int64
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
	UserCode           string
	RequestedIP        string
	ColorSlot          *int
	ColorHex           string
	CreatedAt          time.Time
	DecidedAt          time.Time
}

// UIForYouHistoryRepository reads the For You history.
type UIForYouHistoryRepository interface {
	ListForYouHistoryKeys(ctx context.Context, userID, from int64, newer bool, limit int) ([]UIForYouHistoryKey, error)
	ListForYouHistoryRows(ctx context.Context, userID int64, requestIDs []int64, now time.Time) ([]UIForYouHistoryRow, error)
	ListForYouHistoryEntries(ctx context.Context, userID int64, platformAdmin bool, limit int, now time.Time) ([]UIForYouHistoryEntryRow, error)
}
