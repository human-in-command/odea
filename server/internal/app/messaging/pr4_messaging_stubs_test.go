package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadActivityRepository        = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadActivityRepository        = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadIdentityLookupRepository  = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadIdentityLookupRepository  = (*entryMandateStubRepo)(nil)
	_ messagingports.ThreadInvitesDeliveryRepository = (*stubLivenessRepo)(nil)
	_ messagingports.ThreadInvitesDeliveryRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) ListOpenActivitySessions(context.Context, int64) ([]messagingports.OpenActivitySessionRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSpawnActionEdges(context.Context, []int64) ([]messagingports.SpawnActionEdgeRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]messagingports.RelevantThreadNodeRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListAgentIdentityRows(context.Context, []int64) ([]messagingports.AgentIdentityRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSessionRuntimeRows(context.Context, []int64) ([]messagingports.SessionRuntimeRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSessionListRows(context.Context, []int64) ([]messagingports.SessionListRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListPendingAgentInvites(context.Context, int64) ([]messagingports.RawAgentInvite, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListPendingInvitations(context.Context, int64) ([]messagingports.RawInvitation, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]messagingports.HumanMessageRef, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadReceipts(context.Context, int64, int64) ([]messagingports.ReceiptRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRecipientBoxes(context.Context, int64, int64) ([]messagingports.RecipientBoxRow, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) ListOpenActivitySessions(context.Context, int64) ([]messagingports.OpenActivitySessionRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSpawnActionEdges(context.Context, []int64) ([]messagingports.SpawnActionEdgeRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]messagingports.RelevantThreadNodeRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListAgentIdentityRows(context.Context, []int64) ([]messagingports.AgentIdentityRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSessionRuntimeRows(context.Context, []int64) ([]messagingports.SessionRuntimeRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSessionListRows(context.Context, []int64) ([]messagingports.SessionListRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListPendingAgentInvites(context.Context, int64) ([]messagingports.RawAgentInvite, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListPendingInvitations(context.Context, int64) ([]messagingports.RawInvitation, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]messagingports.HumanMessageRef, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadReceipts(context.Context, int64, int64) ([]messagingports.ReceiptRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRecipientBoxes(context.Context, int64, int64) ([]messagingports.RecipientBoxRow, error) {
	return nil, nil
}
