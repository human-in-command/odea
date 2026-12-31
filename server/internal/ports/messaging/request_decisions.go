package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// RequestDetailRow holds the stored request fields and associated identities.
type RequestDetailRow struct {
	ThreadID        int64
	ThreadSubject   string
	Content         string
	Summary         *string
	OptionsRaw      []byte
	Recommended     *int
	AnswerMode      domain.QuestionAnswerMode
	Urgency         domain.QuestionUrgency
	ExpiresAt       *time.Time
	ExpiredAt       *time.Time
	AnswerOptsRaw   []byte
	AnswerText      *string
	AnsweredAt      *time.Time
	AnsweredByName  *string
	AnsweredByMach  *string
	WithdrawnReason *string
	WithdrawnAt     *time.Time
	CreatedAt       time.Time
	AuthorName      *string
	AuthorMach      *string
	AuthorType      *string
	AuthorCode      *string
	AuthorRole      *string
	AnsweredByType  *string
	AnsweredByCode  *string
	AnsweredByRole  *string
	AuthorID        int64
	AnsweredByID    int64

	ConfidencesRaw []byte
	Stakes         string
	// IsAutomaticAnswer: the answer written on the card is the automatic one,
	// corrected or not (a correction is a separate message).
	IsAutomaticAnswer bool
}

// RequestStatusRaw holds one recipient status row for a request message.
type RequestStatusRaw struct {
	ReceivedAt       *time.Time
	StartedAt        *time.Time
	DoneAt           *time.Time
	ClosedAt         *time.Time
	ClosedCause      string
	EtaMinutes       *int
	Result           *string
	AnswerOptionsRaw []byte
	AnswerText       *string
	AnsweredAt       *time.Time
	LeftAt           *time.Time
	Name             string
	Mach             string
	Code             string
	AgentID          int64
	AgentType        string
	UserID           *int64
	DisplayName      string
}

// ThreadDecisionRaw holds one decision joined with author and speaker names.
type ThreadDecisionRaw struct {
	ID            int64
	ThreadID      int64
	Kind          string
	Text          string
	SaidByHuman   bool
	MessageID     *int64
	CreatedAt     time.Time
	AuthorID      int64
	AuthorName    *string
	AuthorMachine *string
	SessionCode   string
	SaidByID      int64
	SaidByName    *string
	SaidByMachine *string

	CitesAutomaticAnswer bool
}

// RequestDetailRepository loads a request message, participant read floor, and recipient statuses.
type RequestDetailRepository interface {
	GetRequestDetailRow(ctx context.Context, messageID int64) (RequestDetailRow, error)
	GetRequestParticipantReadsFrom(ctx context.Context, threadID, agentID, sessionID int64) (int64, error)
	ListRequestStatusRows(ctx context.Context, messageID int64) ([]RequestStatusRaw, error)
}

// ThreadDecisionsRepository counts and pages decisions in a thread.
type ThreadDecisionsRepository interface {
	CountThreadDecisions(ctx context.Context, threadID int64) (int, error)
	ListThreadDecisionRows(ctx context.Context, threadID, afterID int64, limitPlusOne int) ([]ThreadDecisionRaw, error)
	// RecentThreadDecisionsCursor returns the id after which the recent latest
	// register lines of threadID start, 0 when it holds no more than that.
	RecentThreadDecisionsCursor(ctx context.Context, threadID int64, recent int) (int64, error)
}
