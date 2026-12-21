package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.RequestDetailRepository      = (*stubLivenessRepo)(nil)
	_ messagingports.RequestDetailRepository      = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadDecisionsRepository    = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadDecisionsRepository    = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadDetailListRepository   = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadDetailListRepository   = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadMessagesDataRepository = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadMessagesDataRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) GetRequestDetailRow(context.Context, int64) (messagingports.RequestDetailRow, error) {
	return messagingports.RequestDetailRow{}, nil
}
func (r *stubLivenessRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) ListRequestStatusRows(context.Context, int64) ([]messagingports.RequestStatusRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *stubLivenessRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]messagingports.ThreadDecisionRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) GetUserDisplayNameOrLogin(context.Context, int64) (string, error) {
	return "", nil
}
func (r *stubLivenessRepo) GetDetailHumanAgentID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) GetHumanAgentIDForUser(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) ListRepoColors(context.Context, int64) ([]messagingports.RepoColorRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadGuestsRaw(context.Context, int64) ([]messagingports.ThreadGuestRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListHibernatedHandoffs(context.Context, []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]messagingports.ThreadPinRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadMessageCounts(context.Context, []int64) ([]messagingports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]messagingports.ThreadLastMessageRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) GetThreadTeamID(context.Context, int64) (*int64, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (r *stubLivenessRepo) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return "", nil
}
func (r *stubLivenessRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]messagingports.MessageAttachmentRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListMessageFilesRaw(context.Context, []int64) ([]messagingports.MessageFileRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListMessageExtrasRaw(context.Context, []int64) ([]messagingports.MessageExtraRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadSecretMeta(context.Context, int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) GetRequestDetailRow(context.Context, int64) (messagingports.RequestDetailRow, error) {
	return messagingports.RequestDetailRow{}, nil
}
func (r *entryMandateStubRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) ListRequestStatusRows(context.Context, int64) ([]messagingports.RequestStatusRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]messagingports.ThreadDecisionRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) GetUserDisplayNameOrLogin(context.Context, int64) (string, error) {
	return "", nil
}
func (r *entryMandateStubRepo) GetDetailHumanAgentID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) GetHumanAgentIDForUser(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) ListRepoColors(context.Context, int64) ([]messagingports.RepoColorRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadGuestsRaw(context.Context, int64) ([]messagingports.ThreadGuestRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListHibernatedHandoffs(context.Context, []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]messagingports.ThreadPinRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadMessageCounts(context.Context, []int64) ([]messagingports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]messagingports.ThreadLastMessageRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) GetThreadTeamID(context.Context, int64) (*int64, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return "", nil
}
func (r *entryMandateStubRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]messagingports.MessageAttachmentRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListMessageFilesRaw(context.Context, []int64) ([]messagingports.MessageFileRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListMessageExtrasRaw(context.Context, []int64) ([]messagingports.MessageExtraRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadSecretMeta(context.Context, int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}
