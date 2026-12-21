package auth

import (
	"context"
	"time"
)

// AuthRefusalRow is one aggregated authentication refusal.
type AuthRefusalRow struct {
	Reason   string
	Subject  string
	SourceIP string
	FirstAt  time.Time
	LastAt   time.Time
	Count    int
}

// WriteRefusalRow is one refused write.
type WriteRefusalRow struct {
	ID        int64
	At        time.Time
	SessionID *int64
	AgentID   *int64
	ThreadID  *int64
	Operation string
	Status    int
	Code      string
	UserAgent *string
}

// WriteRefusalFilter narrows the refused writes read: a refusal code and/or a lower bound.
type WriteRefusalFilter struct {
	Code  string
	Since *time.Time
}

// AdminRefusals reads the refusals an administrator inspects.
type AdminRefusals interface {
	// ListAuthRefusals returns a page of authentication refusals, newest first, and their total.
	ListAuthRefusals(ctx context.Context, limit, offset int) ([]AuthRefusalRow, int64, error)
	// ListWriteRefusals returns a page of refused writes, newest first, and the total matching the filter.
	ListWriteRefusals(ctx context.Context, f WriteRefusalFilter, limit, offset int) ([]WriteRefusalRow, int64, error)
	// ProbeWrite proves the database accepts writes: it inserts then deletes a marker
	// refusal in one transaction and commits.
	ProbeWrite(ctx context.Context, now time.Time) error
}
