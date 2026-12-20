package app

import (
	"context"

	"odea/server/internal/ports"
)

var (
	_ ports.ThreadActivityRepository        = (*stubLivenessRepo)(nil)
	_ ports.ThreadActivityRepository        = (*lot1aMsgRepo)(nil)
	_ ports.ThreadActivityRepository        = (*entryMandateStubRepo)(nil)
	_ ports.ThreadIdentityLookupRepository  = (*stubLivenessRepo)(nil)
	_ ports.ThreadIdentityLookupRepository  = (*lot1aMsgRepo)(nil)
	_ ports.ThreadIdentityLookupRepository  = (*entryMandateStubRepo)(nil)
	_ ports.ThreadInvitesDeliveryRepository = (*stubLivenessRepo)(nil)
	_ ports.ThreadInvitesDeliveryRepository = (*lot1aMsgRepo)(nil)
	_ ports.ThreadInvitesDeliveryRepository = (*entryMandateStubRepo)(nil)
)

func (r *stubLivenessRepo) ListOpenActivitySessions(context.Context, int64) ([]ports.OpenActivitySessionRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSpawnActionEdges(context.Context, []int64) ([]ports.SpawnActionEdgeRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]ports.RelevantThreadNodeRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListAgentIdentityRows(context.Context, []int64) ([]ports.AgentIdentityRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSessionRuntimeRows(context.Context, []int64) ([]ports.SessionRuntimeRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListSessionListRows(context.Context, []int64) ([]ports.SessionListRaw, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListPendingAgentInvites(context.Context, int64) ([]ports.RawAgentInvite, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListPendingInvitations(context.Context, int64) ([]ports.RawInvitation, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]ports.HumanMessageRef, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListThreadReceipts(context.Context, int64, int64) ([]ports.ReceiptRow, error) {
	return nil, nil
}
func (r *stubLivenessRepo) ListRecipientBoxes(context.Context, int64, int64) ([]ports.RecipientBoxRow, error) {
	return nil, nil
}

func (r *lot1aMsgRepo) ListOpenActivitySessions(context.Context, int64) ([]ports.OpenActivitySessionRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListSpawnActionEdges(context.Context, []int64) ([]ports.SpawnActionEdgeRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]ports.RelevantThreadNodeRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListAgentIdentityRows(context.Context, []int64) ([]ports.AgentIdentityRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListSessionRuntimeRows(context.Context, []int64) ([]ports.SessionRuntimeRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListSessionListRows(context.Context, []int64) ([]ports.SessionListRaw, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListPendingAgentInvites(context.Context, int64) ([]ports.RawAgentInvite, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListPendingInvitations(context.Context, int64) ([]ports.RawInvitation, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]ports.HumanMessageRef, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListThreadReceipts(context.Context, int64, int64) ([]ports.ReceiptRow, error) {
	return nil, nil
}
func (r *lot1aMsgRepo) ListRecipientBoxes(context.Context, int64, int64) ([]ports.RecipientBoxRow, error) {
	return nil, nil
}

func (r *entryMandateStubRepo) ListOpenActivitySessions(context.Context, int64) ([]ports.OpenActivitySessionRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSpawnActionEdges(context.Context, []int64) ([]ports.SpawnActionEdgeRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRelevantThreadNodes(context.Context, []int64, []int64, []int64) ([]ports.RelevantThreadNodeRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) FilterVisibleOpenThreads(context.Context, []int64, bool, int64) ([]int64, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListAgentIdentityRows(context.Context, []int64) ([]ports.AgentIdentityRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSessionRuntimeRows(context.Context, []int64) ([]ports.SessionRuntimeRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListSessionListRows(context.Context, []int64) ([]ports.SessionListRaw, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListPendingAgentInvites(context.Context, int64) ([]ports.RawAgentInvite, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListPendingInvitations(context.Context, int64) ([]ports.RawInvitation, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]ports.HumanMessageRef, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListThreadReceipts(context.Context, int64, int64) ([]ports.ReceiptRow, error) {
	return nil, nil
}
func (r *entryMandateStubRepo) ListRecipientBoxes(context.Context, int64, int64) ([]ports.RecipientBoxRow, error) {
	return nil, nil
}
