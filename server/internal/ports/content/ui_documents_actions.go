package content

import (
	"context"
	"time"
)

type UIDocumentActionsRepository interface {
	UpsertDeckReadMarker(ctx context.Context, userID, deckID int64, seenAt time.Time) error
	SeedDeckReadRow(ctx context.Context, userID, deckID int64, seenAt time.Time) error
	UpdateDeckReadFiled(ctx context.Context, userID, deckID int64, filedAt time.Time, signalledAt *time.Time) error
	MarkHumanDeckReviewed(ctx context.Context, userID, deckID int64, state string, answeredRound *int, reviewedAt time.Time) error
	UpdateDeckReadTakenOut(ctx context.Context, userID, deckID int64, dismissedAt time.Time, resetToNew bool) error
}

type UIDocumentVisitRepository interface {
	IsDeckVisibleInThread(ctx context.Context, userID, deckID, threadID int64) (bool, error)
	GetDeckReadFiledAt(ctx context.Context, userID, deckID int64) (*time.Time, error)
	UpdateDeckReadOpened(ctx context.Context, userID, deckID int64, openedAt time.Time, clearFiled bool) error
}
