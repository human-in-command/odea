package messaging

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type stubInviteWarningStore struct {
	*stubEntryReceiptRepo
	planEntry         domain.PlanThreadEntry
	hasPlanEntry      bool
	threadZDR         *domain.ThreadZDR
	existingOffline   *int64
	nextOfflineID     int64
	offlineReadsSaved []int64
}

func (store *stubInviteWarningStore) FindPlanThreadEntry(context.Context, int64, int64) (domain.PlanThreadEntry, bool, error) {
	return store.planEntry, store.hasPlanEntry, nil
}

func (store *stubInviteWarningStore) FindAgentReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}

func (store *stubInviteWarningStore) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return store.threadZDR, nil
}

func (store *stubInviteWarningStore) CreateOfflineInvitation(_ context.Context, input messagingports.OfflineInvitationInput) (messagingports.OfflineInvitation, error) {
	store.nextOfflineID++
	readsFrom := input.ReadsFrom
	if store.existingOffline != nil {
		readsFrom = *store.existingOffline
	}
	store.offlineReadsSaved = append(store.offlineReadsSaved, readsFrom)
	return messagingports.OfflineInvitation{ID: store.nextOfflineID, ReadsFrom: readsFrom, IsCreated: store.existingOffline == nil}, nil
}

func (store *stubInviteWarningStore) SetOfflineInvitationMessage(context.Context, int64, int64) error {
	return nil
}

func (store *stubInviteWarningStore) LoadVisibleThread(context.Context, int64, int64) (messagingports.VisibleThreadMeta, error) {
	return messagingports.VisibleThreadMeta{
		ID:          store.thread.ID,
		Subject:     store.thread.Subject,
		State:       string(store.thread.State),
		Scope:       string(store.thread.Scope),
		OwnerUserID: store.thread.OwnerUserID,
		Access:      string(store.thread.Access),
		CreatedBy:   store.thread.CreatedBy,
	}, nil
}

func newInviteWarningTestEnv(linked bool, zdr *domain.ThreadZDR) (*Service, *stubInviteWarningStore, domain.Actor, domain.Actor) {
	now := time.Date(2027, 1, 2, 1, 0, 0, 0, time.UTC)
	ownerID := int64(1)
	inviterSess := int64(10)
	targetSess := int64(30)
	lastMsgID := int64(5)
	base := newStubEntryReceiptRepo(domain.Thread{
		ID:            200,
		Subject:       "Linked thread",
		State:         domain.ThreadStateOpen,
		Scope:         domain.ThreadScopePersonal,
		Access:        domain.ThreadAccessInvitation,
		OwnerUserID:   &ownerID,
		CreatedBy:     1,
		LastMessageID: &lastMsgID,
	})
	base.handles[1] = "inviter@host"
	base.handles[2] = "target@host"
	base.handles[3] = "offline@host"
	base.agents["target@host"] = domain.Agent{ID: 2, Name: "target", MachineID: 1, UserID: &ownerID, AgentType: "claude-code"}
	base.agents["offline@host"] = domain.Agent{ID: 3, Name: "offline", MachineID: 1, UserID: &ownerID, AgentType: "claude-code"}
	base.liveSessions[2] = []domain.SessionDetail{{ID: targetSess, AgentID: 2, Code: "t30", AgentName: "target", MachineName: "host", AgentType: "claude-code", OwnerUserID: ownerID}}
	base.participants = append(base.participants, domain.ThreadParticipant{ID: 1, ThreadID: 200, AgentID: 1, SessionID: &inviterSess, Role: "creator"})

	store := &stubInviteWarningStore{
		stubEntryReceiptRepo: base,
		hasPlanEntry:         linked,
		planEntry:            domain.PlanThreadEntry{OwnerUserID: ownerID, Approval: domain.ThreadApproval{IsLinked: linked}},
		threadZDR:            zdr,
	}
	service := NewService(stubInlineTx{}, Stores{
		ThreadQueries:         store,
		ThreadWrites:          store,
		ThreadLifecycle:       store,
		ParticipantReads:      store,
		ParticipantWrites:     store,
		MessageWrites:         store,
		Receipts:              store,
		AgentResolution:       store,
		AgentIdentity:         store,
		TeamMembership:        store,
		ThreadGrants:          store,
		Availability:          store,
		PendingInvites:        store,
		OfflineInvitations:    store,
		Conduct:               store,
		ThreadView:            store,
		ThreadMessagesContext: store,
		Requests:              store,
		Wakeups:               store,
		PlanThreadEntries:     store,
		ThreadRead:            store,
		ThreadZDR:             store,
	}, store, nil, stubFixedClock{now: now})
	agentActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 1, SessionID: inviterSess, AgentName: "inviter", MachineName: "host"}
	ownerActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, AgentID: 1}
	return service, store, agentActor, ownerActor
}

func TestInviteWarningCodesForHistoryAndOffline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	service, _, agentActor, ownerActor := newInviteWarningTestEnv(false, nil)
	plain, err := service.InviteParticipant(ctx, agentActor, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true, Reason: "help"})
	if err != nil || plain.Warning != "" || len(plain.WarningCodes) != 0 {
		t.Fatalf("plain invite = (%q, %v, %v), want no warning", plain.Warning, plain.WarningCodes, err)
	}
	offline, err := service.InviteParticipant(ctx, ownerActor, InviteParticipantInput{ThreadID: 200, AgentRef: "offline@host", History: true})
	if err != nil || !offline.Offline || !slices.Equal(offline.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningWaitingForSession}) {
		t.Fatalf("plain offline = (%v, %q, %v), want [waiting_for_session]", offline.WarningCodes, offline.Warning, err)
	}

	linkedSvc, linkedStore, linkedAgent, linkedOwner := newInviteWarningTestEnv(true, nil)
	withheld, err := linkedSvc.InviteParticipant(ctx, linkedAgent, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true, Reason: "help"})
	if err != nil || !slices.Equal(withheld.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningHistoryWithheld}) || withheld.Warning != domain.InviteHistoryWithheld {
		t.Fatalf("withheld = (%v, %q, %v)", withheld.WarningCodes, withheld.Warning, err)
	}
	alreadyThere, err := linkedSvc.InviteParticipant(ctx, linkedOwner, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true})
	if err != nil || !slices.Equal(alreadyThere.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningAlreadyPresentWithoutHistory}) || alreadyThere.Warning != domain.InviteAlreadyThere {
		t.Fatalf("already there = (%v, %q, %v)", alreadyThere.WarningCodes, alreadyThere.Warning, err)
	}
	bothOffline, err := linkedSvc.InviteParticipant(ctx, linkedAgent, InviteParticipantInput{ThreadID: 200, AgentRef: "offline@host", History: true, Reason: "help"})
	wantBoth := []domain.InviteWarningCode{domain.InviteWarningHistoryWithheld, domain.InviteWarningWaitingForSession}
	if err != nil || !slices.Equal(bothOffline.WarningCodes, wantBoth) || !strings.Contains(bothOffline.Warning, domain.InviteHistoryWithheld) || !strings.Contains(bothOffline.Warning, "has no open session") {
		t.Fatalf("linked offline = (%v, %q, %v), want %v", bothOffline.WarningCodes, bothOffline.Warning, err, wantBoth)
	}
	zeroReads := int64(0)
	linkedStore.existingOffline = &zeroReads
	clearedOffline, err := linkedSvc.InviteParticipant(ctx, linkedAgent, InviteParticipantInput{ThreadID: 200, AgentRef: "offline@host", History: true, Reason: "help"})
	if err != nil || !slices.Equal(clearedOffline.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningWaitingForSession}) || strings.Contains(clearedOffline.Warning, domain.InviteHistoryWithheld) {
		t.Fatalf("reused open offline = (%v, %q, %v), want only [waiting_for_session]", clearedOffline.WarningCodes, clearedOffline.Warning, err)
	}
}

func TestInviteWarningCodesForZDRAndCombinedHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	nonZDRState := &domain.ThreadZDR{
		Accounts: []domain.ToolAccount{{ID: 1, Provider: "anthropic"}, {ID: 2, Provider: "cursor", ZDR: domain.ZDRMarkYes}},
		Sessions: []domain.ThreadSession{
			{ThreadID: 200, SessionID: 10, AgentID: 1, Tool: "cursor-agent", ClientZDR: true},
			{ThreadID: 200, SessionID: 30, AgentID: 2, Tool: "claude-code"},
		},
	}

	serviceWithHistory, _, _, ownerWithHistory := newInviteWarningTestEnv(false, nonZDRState)
	resWithHistory, err := serviceWithHistory.InviteParticipant(ctx, ownerWithHistory, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true})
	if err != nil || !slices.Equal(resWithHistory.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningNonZDRInClientZDRThreadWithHistory}) || !strings.Contains(resWithHistory.Warning, "already written") {
		t.Fatalf("non-zdr with history = (%v, %q, %v)", resWithHistory.WarningCodes, resWithHistory.Warning, err)
	}

	serviceNoHistory, _, _, ownerNoHistory := newInviteWarningTestEnv(false, nonZDRState)
	resNoHistory, err := serviceNoHistory.InviteParticipant(ctx, ownerNoHistory, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: false})
	if err != nil || !slices.Equal(resNoHistory.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningNonZDRInClientZDRThread}) || strings.Contains(resNoHistory.Warning, "already written") {
		t.Fatalf("non-zdr without history = (%v, %q, %v)", resNoHistory.WarningCodes, resNoHistory.Warning, err)
	}

	clientArrivesState := &domain.ThreadZDR{
		Accounts: []domain.ToolAccount{{ID: 1, Provider: "anthropic"}, {ID: 2, Provider: "cursor", ZDR: domain.ZDRMarkYes}},
		Sessions: []domain.ThreadSession{
			{ThreadID: 200, SessionID: 10, AgentID: 1, Tool: "claude-code"},
			{ThreadID: 200, SessionID: 30, AgentID: 2, Tool: "cursor-agent", ClientZDR: true},
		},
	}
	serviceClient, _, _, ownerClient := newInviteWarningTestEnv(false, clientArrivesState)
	resClient, err := serviceClient.InviteParticipant(ctx, ownerClient, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true})
	if err != nil || !slices.Equal(resClient.WarningCodes, []domain.InviteWarningCode{domain.InviteWarningClientZDRInNonZDRThread}) || !strings.Contains(resClient.Warning, "works for a client") {
		t.Fatalf("client in non-zdr = (%v, %q, %v)", resClient.WarningCodes, resClient.Warning, err)
	}

	linkedService, _, linkedAgent, _ := newInviteWarningTestEnv(true, nonZDRState)
	combined, err := linkedService.InviteParticipant(ctx, linkedAgent, InviteParticipantInput{ThreadID: 200, AgentRef: "target@host", History: true, Reason: "help"})
	wantCombined := []domain.InviteWarningCode{domain.InviteWarningHistoryWithheld, domain.InviteWarningNonZDRInClientZDRThread}
	if err != nil || !slices.Equal(combined.WarningCodes, wantCombined) || !strings.Contains(combined.Warning, domain.InviteHistoryWithheld) || !strings.Contains(combined.Warning, "Claude Code is not ZDR") || strings.Contains(combined.Warning, "already written") {
		t.Fatalf("combined linked + zdr = (%v, %q, %v), want %v", combined.WarningCodes, combined.Warning, err, wantCombined)
	}
}
