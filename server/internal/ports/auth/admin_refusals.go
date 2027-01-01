package auth

import (
	"context"
	"time"
)

type AuthRefusalRow struct {
	Reason   string
	Subject  string
	SourceIP string
	FirstAt  time.Time
	LastAt   time.Time
	Count    int
}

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

type WriteRefusalFilter struct {
	Code  string
	Since *time.Time
}

type AdminRefusals interface {
	ListAuthRefusals(ctx context.Context, limit, offset int) ([]AuthRefusalRow, int64, error)
	ListWriteRefusals(ctx context.Context, f WriteRefusalFilter, limit, offset int) ([]WriteRefusalRow, int64, error)
	ProbeWrite(ctx context.Context, now time.Time) error
}
