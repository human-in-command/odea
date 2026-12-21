package messaging

import "context"

// VisibleThreadMeta holds thread metadata loaded for a visible UI operator
// action or read.
type VisibleThreadMeta struct {
	ID             int64
	Subject        string
	Goal           *string
	State          string
	Scope          string
	OwnerUserID    *int64
	TeamID         *int64
	TeamVisibility string
	Access         string
	CreatedBy      int64
}

// ThreadReadRepository provides thin thread read queries for MessagingService.
type ThreadReadRepository interface {
	LoadVisibleThread(ctx context.Context, threadID, viewerUserID int64) (VisibleThreadMeta, error)
}
