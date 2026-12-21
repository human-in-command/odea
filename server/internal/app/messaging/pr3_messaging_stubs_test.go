package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.UIMessagePostRepository = (*stubLivenessRepo)(nil)
	_ messagingports.UIMessagePostRepository = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadViewRepository    = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadViewRepository    = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) DocumentInThreadExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *stubLivenessRepo) MessageInThreadExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *stubLivenessRepo) FindThreadParticipantByAgent(context.Context, int64, int64) (int64, *int64, error) {
	return 0, nil, nil
}
func (r *stubLivenessRepo) FindThreadParticipantByAvailability(context.Context, int64, int64, int64) (int64, *int64, error) {
	return 0, nil, nil
}
func (r *stubLivenessRepo) FindSessionRecipient(context.Context, string, bool, int64) (int64, int64, error) {
	return 0, 0, nil
}
func (r *stubLivenessRepo) FindAgentRecipient(context.Context, string, string, bool, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetUserDisplayName(context.Context, int64) (string, error) {
	return "", nil
}
func (r *stubLivenessRepo) ListAnnouncementsForMessages(context.Context, []int64) ([]messagingports.AnnouncementRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) LookupThreadTeams(context.Context, []int64) (map[int64]messagingports.ThreadTeamMeta, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadSessionNames(context.Context, int64, []string) (map[string]string, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadWakeupsRaw(context.Context, int64) ([]messagingports.RawThreadWakeup, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) DocumentInThreadExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *entryMandateStubRepo) MessageInThreadExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (r *entryMandateStubRepo) FindThreadParticipantByAgent(context.Context, int64, int64) (int64, *int64, error) {
	return 0, nil, nil
}
func (r *entryMandateStubRepo) FindThreadParticipantByAvailability(context.Context, int64, int64, int64) (int64, *int64, error) {
	return 0, nil, nil
}
func (r *entryMandateStubRepo) FindSessionRecipient(context.Context, string, bool, int64) (int64, int64, error) {
	return 0, 0, nil
}
func (r *entryMandateStubRepo) FindAgentRecipient(context.Context, string, string, bool, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetUserDisplayName(context.Context, int64) (string, error) {
	return "", nil
}
func (r *entryMandateStubRepo) ListAnnouncementsForMessages(context.Context, []int64) ([]messagingports.AnnouncementRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) LookupThreadTeams(context.Context, []int64) (map[int64]messagingports.ThreadTeamMeta, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadSessionNames(context.Context, int64, []string) (map[string]string, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadWakeupsRaw(context.Context, int64) ([]messagingports.RawThreadWakeup, error) {
	return nil, nil
}
