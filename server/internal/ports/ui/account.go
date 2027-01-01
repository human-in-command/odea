package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIDocumentDetailRow struct {
	ID            int64
	ThreadID      int64
	ThreadSubject string
	DeckID        *int64
	Title         string
	Content       string
	Handle        string
	AgentName     string
	MachineName   string
	AgentType     string
	OwnerUserID   int64
	CreatedAt     time.Time
	ArchivedAt    *time.Time
	ArchivedBy    *string
	Audience      *string
	PinnedAt      *time.Time
	PinnedBy      *string
	Version       *int
}

type UIAuthFactorRow struct {
	ID         int64
	Kind       string
	Label      *string
	RawData    []byte
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

type UILoginRow struct {
	ID          int64
	At          time.Time
	OK          bool
	Login       string
	DisplayName string
	IP          string
	Origin      string
	Browser     string
	NewIP       bool
	Method      string
	CreatedBy   string
	SeenAt      *time.Time
}

type UIMachineChoiceRow struct {
	ID          int64
	MachineName string
	Kind        domain.ChoiceKind
	Key         string
	State       domain.ChoiceState
	DecidedAt   time.Time
	DecidedBy   string
}

type UIAccountRepository interface {
	GetUIDocument(ctx context.Context, docID, viewerUserID int64) (UIDocumentDetailRow, error)
	ListAuthFactors(ctx context.Context, userID int64) ([]UIAuthFactorRow, error)
	ListAdminEnrollments(ctx context.Context, ownerUserID int64, stateFilter string, limit int, now time.Time) ([]domain.Enrollment, error)
	ListUILogins(ctx context.Context, all bool, userID int64, limit int) ([]UILoginRow, error)
	MarkUILoginSeen(ctx context.Context, loginID, userID int64, now time.Time) (found bool, err error)
	ListUIMachineChoices(ctx context.Context, ownerUserID int64) ([]UIMachineChoiceRow, error)
}
