package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIDocumentDetailRow holds the persisted document fields and author identity
// returned for GET /api/v3/ui/documents/{document_id}.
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

// UIAuthFactorRow holds a persisted authentication factor for an operator.
type UIAuthFactorRow struct {
	ID         int64
	Kind       string
	Label      *string
	RawData    []byte
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// UILoginRow holds one UI sign-in audit record joined with user identity.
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

// UIMachineChoiceRow holds one persisted machine inventory decision.
type UIMachineChoiceRow struct {
	ID          int64
	MachineName string
	Kind        domain.ChoiceKind
	Key         string
	State       domain.ChoiceState
	DecidedAt   time.Time
	DecidedBy   string
}

// UIAccountRepository provides persistence for UI document details, auth
// factors, admin enrollments, login history, and machine inventory choices.
type UIAccountRepository interface {
	GetUIDocument(ctx context.Context, docID, viewerUserID int64) (UIDocumentDetailRow, error)
	ListAuthFactors(ctx context.Context, userID int64) ([]UIAuthFactorRow, error)
	ListAdminEnrollments(ctx context.Context, ownerUserID int64, stateFilter string, limit int, now time.Time) ([]domain.Enrollment, error)
	ListUILogins(ctx context.Context, all bool, userID int64, limit int) ([]UILoginRow, error)
	MarkUILoginSeen(ctx context.Context, loginID, userID int64, now time.Time) (found bool, err error)
	ListUIMachineChoices(ctx context.Context, ownerUserID int64) ([]UIMachineChoiceRow, error)
}
