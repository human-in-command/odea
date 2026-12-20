package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.RequestDetailRepository      = (*stubLivenessRepo)(nil)
	_ ports.RequestDetailRepository      = (*lot1aMsgRepo)(nil)
	_ ports.RequestDetailRepository      = (*entryMandateStubRepo)(nil)
	_ ports.ThreadDecisionsRepository    = (*stubLivenessRepo)(nil)
	_ ports.ThreadDecisionsRepository    = (*lot1aMsgRepo)(nil)
	_ ports.ThreadDecisionsRepository    = (*entryMandateStubRepo)(nil)
	_ ports.ThreadDetailListRepository   = (*stubLivenessRepo)(nil)
	_ ports.ThreadDetailListRepository   = (*lot1aMsgRepo)(nil)
	_ ports.ThreadDetailListRepository   = (*entryMandateStubRepo)(nil)
	_ ports.ThreadMessagesDataRepository = (*stubLivenessRepo)(nil)
	_ ports.ThreadMessagesDataRepository = (*lot1aMsgRepo)(nil)
	_ ports.ThreadMessagesDataRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) GetRequestDetailRow(context.Context, int64) (ports.RequestDetailRow, error) {
	return ports.RequestDetailRow{}, nil
}
func (r *stubLivenessRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *stubLivenessRepo) ListRequestStatusRows(context.Context, int64) ([]ports.RequestStatusRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *stubLivenessRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]ports.ThreadDecisionRaw, error) {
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
func (r *stubLivenessRepo) ListRepoColors(context.Context, int64) ([]ports.RepoColorRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadGuestsRaw(context.Context, int64) ([]ports.ThreadGuestRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListHibernatedHandoffs(context.Context, []int64) ([]ports.HibernatedHandoffRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]ports.ThreadPinRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadMessageCounts(context.Context, []int64) ([]ports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]ports.ThreadLastMessageRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]ports.ThreadNextWakeupRaw, error) {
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
func (r *stubLivenessRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]ports.MessageAttachmentRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListMessageFilesRaw(context.Context, []int64) ([]ports.MessageFileRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListMessageExtrasRaw(context.Context, []int64) ([]ports.MessageExtraRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadSecretMeta(context.Context, int64) ([]ports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}

func (r *lot1aMsgRepo) GetRequestDetailRow(context.Context, int64) (ports.RequestDetailRow, error) {
	return ports.RequestDetailRow{}, nil
}
func (r *lot1aMsgRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) ListRequestStatusRows(context.Context, int64) ([]ports.RequestStatusRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]ports.ThreadDecisionRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) GetUserDisplayNameOrLogin(context.Context, int64) (string, error) {
	return "", nil
}
func (r *lot1aMsgRepo) GetDetailHumanAgentID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) GetHumanAgentIDForUser(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *lot1aMsgRepo) ListRepoColors(context.Context, int64) ([]ports.RepoColorRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadGuestsRaw(context.Context, int64) ([]ports.ThreadGuestRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListHibernatedHandoffs(context.Context, []int64) ([]ports.HibernatedHandoffRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]ports.ThreadPinRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadMessageCounts(context.Context, []int64) ([]ports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]ports.ThreadLastMessageRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]ports.ThreadNextWakeupRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) GetThreadTeamID(context.Context, int64) (*int64, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return "", nil
}
func (r *lot1aMsgRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]ports.MessageAttachmentRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListMessageFilesRaw(context.Context, []int64) ([]ports.MessageFileRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListMessageExtrasRaw(context.Context, []int64) ([]ports.MessageExtraRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadSecretMeta(context.Context, int64) ([]ports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) GetRequestDetailRow(context.Context, int64) (ports.RequestDetailRow, error) {
	return ports.RequestDetailRow{}, nil
}
func (r *entryMandateStubRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) ListRequestStatusRows(context.Context, int64) ([]ports.RequestStatusRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return 0, nil
}
func (r *entryMandateStubRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]ports.ThreadDecisionRaw, error) {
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
func (r *entryMandateStubRepo) ListRepoColors(context.Context, int64) ([]ports.RepoColorRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadGuestsRaw(context.Context, int64) ([]ports.ThreadGuestRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListHibernatedHandoffs(context.Context, []int64) ([]ports.HibernatedHandoffRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]ports.ThreadPinRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadMessageCounts(context.Context, []int64) ([]ports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]ports.ThreadLastMessageRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]ports.ThreadCountRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]ports.ThreadNextWakeupRaw, error) {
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
func (r *entryMandateStubRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]ports.MessageAttachmentRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListMessageFilesRaw(context.Context, []int64) ([]ports.MessageFileRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListMessageExtrasRaw(context.Context, []int64) ([]ports.MessageExtraRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadSecretMeta(context.Context, int64) ([]ports.MessageSecretMetaRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}
