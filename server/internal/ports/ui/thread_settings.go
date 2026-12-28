package ui

import (
	"context"
	"time"
)

// UIThreadSettingsRepository persists thread pins.
type UIThreadSettingsRepository interface {
	PinThread(ctx context.Context, userID, threadID int64, now time.Time) (alreadyPinned bool, err error)
	SetThreadPinMark(ctx context.Context, userID, threadID int64, kind string, note *string, now time.Time) (pinnedAt time.Time, err error)
	UnpinThread(ctx context.Context, userID, threadID int64) error
}

// UIRepoColorsRepository persists repository network color choices for an operator.
type UIRepoColorsRepository interface {
	SetRepoColorSlot(ctx context.Context, ownerUserID int64, repo string, slot int, setBy string, now time.Time) error
	SetRepoCustomColor(ctx context.Context, ownerUserID int64, repo, hexColor, setBy string, now time.Time) error
}

// UIJoinRequestsWriteRepository persists join-request dismissals.
type UIJoinRequestsWriteRepository interface {
	DismissJoinRequest(ctx context.Context, requestID, viewerUserID int64) (deleted bool, err error)
}
