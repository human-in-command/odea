package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PermissionWaitCard struct {
	ID          int64
	SessionID   int64
	Key         string // start of the blockage (RFC 3339 UTC)
	Tool        string
	Description string
	Seen        bool
	RequestedAt time.Time
	Handle      string
	AgentType   string
	Repo        string
	Machine     string
	SessionCode string
	SessionRole string
}

type UIActionCloseTarget struct {
	Type  string
	State domain.ActionState
}

type UIActionsRepository interface {
	GetUIActionForClose(ctx context.Context, actionID, ownerUserID int64) (UIActionCloseTarget, error)
	MarkPermissionWaitActionSeen(ctx context.Context, actionID int64, closedBy string, seenAt time.Time) (bool, error)
	CloseUIAction(ctx context.Context, actionID int64, state domain.ActionState, finishedAt time.Time, closedBy string) (bool, error)
	ListOpenPermissionWaitCards(ctx context.Context, ownerUserID int64) ([]PermissionWaitCard, error)
	ListOwnedThreadOpenSessionsForPermissionWaits(ctx context.Context, threadID, ownerUserID int64) ([]PermissionWaitCard, error)
}
