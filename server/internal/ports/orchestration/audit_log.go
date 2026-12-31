package orchestration

import (
	"context"

	"odea/server/internal/domain"
)

type AuditLogRepository interface {
	RecordAuditLog(ctx context.Context, entry domain.AuditLogEntry) error
}
