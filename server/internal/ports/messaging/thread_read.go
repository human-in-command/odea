package messaging

import "context"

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

type ThreadReadRepository interface {
	LoadVisibleThread(ctx context.Context, threadID, viewerUserID int64) (VisibleThreadMeta, error)
}
