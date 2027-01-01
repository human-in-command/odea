package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CrewTemplateRepository interface {
	FindSeatedOpener(ctx context.Context, sessionID int64) (domain.SeatedOpener, bool, error)
	RecordCrewThread(ctx context.Context, origin domain.CrewThreadOrigin) error
	RecordCrewWakeup(ctx context.Context, wakeupID int64, origin domain.StructureOrigin) error
	EnterOwnerAtOpening(ctx context.Context, threadID, ownerUserID int64, now time.Time) error
	PinThreadDocuments(ctx context.Context, threadID int64, pins []domain.CrewPin, now time.Time) error
}
