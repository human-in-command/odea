package app

import (
	"context"
	"testing"

	"odea/server/internal/ports"
)

type stubPR4DetailRepo struct {
	ports.MessagingRepository
	agents          []ports.AgentIdentityRaw
	runtimes        []ports.SessionRuntimeRaw
	listRows        []ports.SessionListRaw
	agentInvites    []ports.RawAgentInvite
	invitations     []ports.RawInvitation
	humanMsgs       []ports.HumanMessageRef
	receipts        []ports.ReceiptRow
	boxes           []ports.RecipientBoxRow
	identitiesCalls int
	runtimeCalls    int
	listCalls       int
}

func (s *stubPR4DetailRepo) ListAgentIdentityRows(context.Context, []int64) ([]ports.AgentIdentityRaw, error) {
	s.identitiesCalls++
	return s.agents, nil
}
func (s *stubPR4DetailRepo) ListSessionRuntimeRows(context.Context, []int64) ([]ports.SessionRuntimeRaw, error) {
	s.runtimeCalls++
	return s.runtimes, nil
}
func (s *stubPR4DetailRepo) ListSessionListRows(context.Context, []int64) ([]ports.SessionListRaw, error) {
	s.listCalls++
	return s.listRows, nil
}
func (s *stubPR4DetailRepo) ListPendingAgentInvites(context.Context, int64) ([]ports.RawAgentInvite, error) {
	return s.agentInvites, nil
}
func (s *stubPR4DetailRepo) ListPendingInvitations(context.Context, int64) ([]ports.RawInvitation, error) {
	return s.invitations, nil
}
func (s *stubPR4DetailRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]ports.HumanMessageRef, error) {
	return s.humanMsgs, nil
}
func (s *stubPR4DetailRepo) ListThreadReceipts(context.Context, int64, int64) ([]ports.ReceiptRow, error) {
	return s.receipts, nil
}
func (s *stubPR4DetailRepo) ListRecipientBoxes(context.Context, int64, int64) ([]ports.RecipientBoxRow, error) {
	return s.boxes, nil
}

func TestThreadIdentityInvitesDeliveryParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &stubPR4DetailRepo{
		agents:       []ports.AgentIdentityRaw{{AgentID: 1, Name: "a"}},
		runtimes:     []ports.SessionRuntimeRaw{{ID: 2, Code: "c2"}},
		listRows:     []ports.SessionListRaw{{ID: 3, Code: "c3"}},
		agentInvites: []ports.RawAgentInvite{{ID: 4}},
		invitations:  []ports.RawInvitation{{ID: 5}},
		humanMsgs:    []ports.HumanMessageRef{{ID: 6, AuthorAgent: 1}},
		receipts:     []ports.ReceiptRow{{Upto: 7, ReadsFrom: 1}},
		boxes:        []ports.RecipientBoxRow{{SessionID: 8, BoxUpto: 9, ReadsFrom: 1}},
	}
	svc := NewMessagingService(nil, repo, nil, nil, nil)

	if got, err := svc.ListAgentIdentityRows(ctx, nil); err != nil || got != nil || repo.identitiesCalls != 0 {
		t.Fatalf("empty agentIDs should short-circuit")
	}
	if got, err := svc.ListSessionRuntimeRows(ctx, nil); err != nil || got != nil || repo.runtimeCalls != 0 {
		t.Fatalf("empty sessionIDs should short-circuit")
	}
	if got, err := svc.ListSessionListRows(ctx, nil); err != nil || got != nil || repo.listCalls != 0 {
		t.Fatalf("empty sessionIDs should short-circuit")
	}
	if got, err := svc.ListAgentIdentityRows(ctx, []int64{1}); err != nil || len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("ListAgentIdentityRows = %+v, %v", got, err)
	}
	if got, err := svc.ListSessionRuntimeRows(ctx, []int64{2}); err != nil || len(got) != 1 || got[0].Code != "c2" {
		t.Fatalf("ListSessionRuntimeRows = %+v, %v", got, err)
	}
	if got, err := svc.ListSessionListRows(ctx, []int64{3}); err != nil || len(got) != 1 || got[0].Code != "c3" {
		t.Fatalf("ListSessionListRows = %+v, %v", got, err)
	}
	if got, err := svc.ListPendingAgentInvites(ctx, 10); err != nil || len(got) != 1 || got[0].ID != 4 {
		t.Fatalf("ListPendingAgentInvites = %+v, %v", got, err)
	}
	if got, err := svc.ListPendingInvitations(ctx, 10); err != nil || len(got) != 1 || got[0].ID != 5 {
		t.Fatalf("ListPendingInvitations = %+v, %v", got, err)
	}
	if got, err := svc.ListRecentHumanMessages(ctx, 10, 1); err != nil || len(got) != 1 || got[0].ID != 6 {
		t.Fatalf("ListRecentHumanMessages = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadReceipts(ctx, 10, 1); err != nil || len(got) != 1 || got[0].Upto != 7 {
		t.Fatalf("ListThreadReceipts = %+v, %v", got, err)
	}
	if got, err := svc.ListRecipientBoxes(ctx, 10, 1); err != nil || len(got) != 1 || got[0].SessionID != 8 {
		t.Fatalf("ListRecipientBoxes = %+v, %v", got, err)
	}
}
