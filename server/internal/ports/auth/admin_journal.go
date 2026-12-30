package auth

import (
	"context"

	"odea/server/internal/domain"
)

type AdminJournal interface {
	ListOwnedOrganizationIDs(ctx context.Context, userID int64) ([]int64, error)
	ListJournalActions(ctx context.Context, selection domain.JournalSelection, limit int) ([]domain.JournalEntry, error)
	ListJournalSignIns(ctx context.Context, limit int) ([]domain.JournalEntry, error)
}
