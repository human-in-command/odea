package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// PermissionRepository persists permission requests, decisions, closures,
// and security audit log entries.
type PermissionRepository interface {
	UpsertPermissionRequest(ctx context.Context, pr domain.PermissionRequest) (domain.PermissionRequest, error)
	GetPermissionRequest(ctx context.Context, requestID string) (domain.PermissionRequest, error)
	GetPermissionOwner(ctx context.Context, requestID string) (ownerUserID int64, err error)
	DecidePermissionRequest(ctx context.Context, requestID, state, decision, reason, decidedBy string, now time.Time) (domain.PermissionRequest, error)
	ClosePermissionRequest(ctx context.Context, requestID string, machineID int64, state, reason string, now time.Time) (bool, error)
	RecordAuditLog(ctx context.Context, entry domain.AuditLogEntry) error
}

// PermissionWaitRepository stores permission wait cards in the actions table.
type PermissionWaitRepository interface {
	// LockSessionRow serializes concurrent activity reports of a session so
	// concurrent reports never create duplicate cards for the same blockage.
	LockSessionRow(ctx context.Context, sessionID int64) error
	ListOpenPermissionWaits(ctx context.Context, sessionID int64) ([]domain.OpenPermissionWait, error)
	PermissionWaitExistsForKey(ctx context.Context, sessionID int64, key string) (bool, error)
	CreatePermissionWait(ctx context.Context, sessionID int64, key string, perm *domain.PermissionBlock, now time.Time) (int64, error)
	SetPermissionWaitDescription(ctx context.Context, id int64, perm *domain.PermissionBlock) error
	// ClosePermissionWait closes an open card, erasing its description.
	ClosePermissionWait(ctx context.Context, id int64, state string, result domain.PermissionWaitResult, now time.Time) (bool, error)
}

// PermissionRequestLifecycleRepository covers the permission request lifecycle
// beyond the human answer: closing on activity and delivery marking.
type PermissionRequestLifecycleRepository interface {
	ListOpenPermissionRequestsForSession(ctx context.Context, sessionID int64) ([]domain.PermissionRequest, error)
	// MarkPermissionRequestDelivered records that the decision reached the connector.
	MarkPermissionRequestDelivered(ctx context.Context, requestID string, now time.Time) (bool, error)
}
