package messaging

import (
	"context"
	"time"

	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadEntryMandateRepository = (*stubLivenessRepo)(nil)
)

// --- *stubLivenessRepo ---

func (r *stubLivenessRepo) GetThreadEntryMeta(context.Context, int64) (messagingports.ThreadEntryMeta, error) {
	return messagingports.ThreadEntryMeta{}, nil
}
func (r *stubLivenessRepo) IsNonGuestTeamMember(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *stubLivenessRepo) IsSessionThreadParticipant(context.Context, int64, int64, int64) (bool, error) {
	return false, nil
}
func (r *stubLivenessRepo) CountRecentEntryRequests(context.Context, int64, int64, time.Time) (int, error) {
	return 0, nil
}
func (r *stubLivenessRepo) CreateEntryRequest(context.Context, int64, int64, int64, string, time.Time) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetAgentIdentityByID(context.Context, int64) (messagingports.ThreadCreatorInfo, error) {
	return messagingports.ThreadCreatorInfo{}, nil
}
func (r *stubLivenessRepo) IsSessionOpen(context.Context, int64) (bool, error) {
	return false, nil
}
func (r *stubLivenessRepo) InsertSignalBreadcrumb(context.Context, int64, int64, string, *int64, time.Time, *int64) error {
	return nil
}
func (r *stubLivenessRepo) ListPendingEntryRequests(context.Context, int64) ([]messagingports.PendingEntryRequestRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) DeleteEntryRequest(context.Context, int64) error {
	return nil
}
func (r *stubLivenessRepo) TakeThreadMandateTx(context.Context, messagingports.TakeThreadMandateTxParams, func(messagingports.ThreadMandateLockRow) error) (int64, error) {
	return 0, nil
}
