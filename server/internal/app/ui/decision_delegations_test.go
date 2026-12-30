package ui

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubDecisionDelegationRepo struct {
	agents      map[int64]uiports.UIOwnedAgentRow
	machines    map[int64]domain.Machine
	delegations map[int64]uiports.DecisionDelegationViewRow
	liaisons    map[int64]bool
	nextID      int64
	toolState   uiports.DelegatedFreeToolContext
	writtenBy   string
	writtenTool string
}

var (
	_ uiports.DecisionDelegationRepository       = (*stubDecisionDelegationRepo)(nil)
	_ uiports.DecisionDelegationLookupRepository = (*stubDecisionDelegationRepo)(nil)
)

func (s *stubDecisionDelegationRepo) ResolveDelegationAgentByID(_ context.Context, ownerUserID, agentID int64) (uiports.UIOwnedAgentRow, error) {
	row, ok := s.agents[agentID]
	if !ok || ownerUserID <= 0 {
		return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (s *stubDecisionDelegationRepo) ResolveDelegationAgentByHandle(_ context.Context, ownerUserID int64, agentName, machineName string) (uiports.UIOwnedAgentRow, error) {
	if ownerUserID <= 0 {
		return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
	}
	for _, row := range s.agents {
		if row.Name == agentName && row.MachineName == machineName {
			return row, nil
		}
	}
	return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
}

func (s *stubDecisionDelegationRepo) ListOwnedMachinesByIDs(_ context.Context, ownerUserID int64, machineIDs []int64) ([]domain.Machine, error) {
	out := make([]domain.Machine, 0, len(machineIDs))
	for _, machineID := range machineIDs {
		if machine, ok := s.machines[machineID]; ok && machine.OwnerUserID == ownerUserID {
			out = append(out, machine)
		}
	}
	return out, nil
}

func (s *stubDecisionDelegationRepo) IsLiaisonSession(_ context.Context, sessionID int64) (bool, error) {
	return s.liaisons[sessionID], nil
}

func (s *stubDecisionDelegationRepo) ListDecisionDelegations(_ context.Context, ownerUserID int64) ([]uiports.DecisionDelegationViewRow, error) {
	out := make([]uiports.DecisionDelegationViewRow, 0, len(s.delegations))
	for _, row := range s.delegations {
		if row.OwnerUserID == ownerUserID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *stubDecisionDelegationRepo) GetDecisionDelegation(_ context.Context, ownerUserID, delegationID int64) (uiports.DecisionDelegationViewRow, error) {
	row, ok := s.delegations[delegationID]
	if !ok || row.OwnerUserID != ownerUserID {
		return uiports.DecisionDelegationViewRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (s *stubDecisionDelegationRepo) CreateDecisionDelegationTx(_ context.Context, params uiports.CreateDecisionDelegationParams) (int64, error) {
	s.nextID++
	id := s.nextID
	agent := s.agents[params.AgentID]
	refs := make([]uiports.DecisionDelegationMachineRef, 0, len(params.MachineIDs))
	for _, machineID := range params.MachineIDs {
		refs = append(refs, uiports.DecisionDelegationMachineRef{ID: machineID, Name: s.machines[machineID].Name})
	}
	if s.delegations == nil {
		s.delegations = make(map[int64]uiports.DecisionDelegationViewRow)
	}
	s.delegations[id] = uiports.DecisionDelegationViewRow{
		ID:               id,
		OwnerUserID:      params.OwnerUserID,
		AgentID:          params.AgentID,
		AgentName:        agent.Name,
		AgentMachineName: agent.MachineName,
		Kind:             params.Kind,
		Machines:         refs,
		ExpiresAt:        params.ExpiresAt,
		GrantedAt:        params.Now,
	}
	return id, nil
}

func (s *stubDecisionDelegationRepo) UpdateDecisionDelegationTx(_ context.Context, params uiports.UpdateDecisionDelegationParams) error {
	row, ok := s.delegations[params.DelegationID]
	if !ok || row.OwnerUserID != params.OwnerUserID {
		return domain.ErrNotFound
	}
	refs := make([]uiports.DecisionDelegationMachineRef, 0, len(params.MachineIDs))
	for _, machineID := range params.MachineIDs {
		refs = append(refs, uiports.DecisionDelegationMachineRef{ID: machineID, Name: s.machines[machineID].Name})
	}
	updatedAt := params.Now
	row.Machines = refs
	row.ExpiresAt = params.ExpiresAt
	row.UpdatedAt = &updatedAt
	s.delegations[params.DelegationID] = row
	return nil
}

func (s *stubDecisionDelegationRepo) WithdrawDecisionDelegationTx(_ context.Context, ownerUserID, delegationID int64, now time.Time) (bool, error) {
	row, ok := s.delegations[delegationID]
	if !ok || row.OwnerUserID != ownerUserID {
		return false, domain.ErrNotFound
	}
	if row.WithdrawnAt != nil {
		return false, nil
	}
	withdrawnAt := now
	row.WithdrawnAt = &withdrawnAt
	s.delegations[delegationID] = row
	return true, nil
}

func (s *stubDecisionDelegationRepo) AcceptDelegatedFreeToolTx(
	_ context.Context,
	params uiports.DelegatedFreeToolTxParams,
	decide uiports.DelegatedFreeToolDecider,
) (uiports.DelegatedFreeToolWriteResult, error) {
	chosen, err := decide(s.toolState)
	if err != nil {
		return uiports.DelegatedFreeToolWriteResult{}, err
	}
	s.writtenBy = params.DecidedBy
	s.writtenTool = params.Tool
	return uiports.DelegatedFreeToolWriteResult{
		MachineID:    s.toolState.MachineID,
		MachineName:  s.toolState.MachineName,
		Tool:         params.Tool,
		DecidedBy:    params.DecidedBy,
		DecidedAt:    params.Now,
		DelegationID: chosen.ID,
	}, nil
}

func TestUIServiceDecisionDelegationsLifecycleAndGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	retiredAt := now.Add(-time.Hour)
	repo := &stubDecisionDelegationRepo{
		agents: map[int64]uiports.UIOwnedAgentRow{
			50: {ID: 50, Name: "worker", MachineName: "laptop"},
		},
		machines: map[int64]domain.Machine{
			2: {ID: 2, OwnerUserID: 10, Name: "box", Kind: "machine"},
			3: {ID: 3, OwnerUserID: 10, Name: "retired-box", Kind: "machine", RetiredAt: &retiredAt},
			4: {ID: 4, OwnerUserID: 99, Name: "foreign-box", Kind: "machine"},
		},
	}
	svc := NewService(Stores{DecisionDelegations: repo, DecisionDelegationLookup: repo}, ports.NewFakeClock(now), "test")
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 10, UserLogin: "alice"}
	exp := now.Add(7 * 24 * time.Hour).Format(time.RFC3339)

	for _, nonOwner := range []domain.Actor{
		{Kind: domain.ActorSession, UserID: 10, SessionID: 100, AgentID: 50},
		{Kind: domain.ActorGateway, UserID: 10, GatewayID: 5},
		{Kind: domain.ActorMachine, UserID: 10, MachineID: 2},
	} {
		if _, err := svc.CreateDecisionDelegation(context.Background(), nonOwner, CreateDecisionDelegationInput{
			AgentRef: "worker@laptop", Kind: "accept_free_tool", MachineIDs: []int64{2}, ExpiresAt: exp,
		}); err == nil {
			t.Fatalf("expected 403 for %s grant", nonOwner.Kind)
		} else {
			assertRefusalStatus(t, err, http.StatusForbidden)
		}
		if _, err := svc.UpdateDecisionDelegation(context.Background(), nonOwner, UpdateDecisionDelegationInput{
			DelegationID: 1, ExpiresAt: exp, HasExpiresAt: true,
		}); err == nil {
			t.Fatalf("expected 403 for %s update", nonOwner.Kind)
		} else {
			assertRefusalStatus(t, err, http.StatusForbidden)
		}
		if _, err := svc.WithdrawDecisionDelegation(context.Background(), nonOwner, 1); err == nil {
			t.Fatalf("expected 403 for %s withdraw", nonOwner.Kind)
		} else {
			assertRefusalStatus(t, err, http.StatusForbidden)
		}
	}

	if _, err := svc.CreateDecisionDelegation(context.Background(), owner, CreateDecisionDelegationInput{
		AgentRef: "worker@laptop", Kind: "accept_free_tool", MachineIDs: []int64{4}, ExpiresAt: exp,
	}); err == nil {
		t.Fatal("expected 404 for foreign machine")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	if _, err := svc.CreateDecisionDelegation(context.Background(), owner, CreateDecisionDelegationInput{
		AgentRef: "worker@laptop", Kind: "accept_free_tool", MachineIDs: []int64{3}, ExpiresAt: exp,
	}); err == nil {
		t.Fatal("expected 409 for retired machine")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}

	created, err := svc.CreateDecisionDelegation(context.Background(), owner, CreateDecisionDelegationInput{
		AgentRef: "worker@laptop", Kind: "accept_free_tool", MachineIDs: []int64{2}, ExpiresAt: exp,
	})
	if err != nil || created.ID != 1 || created.Status != domain.DecisionDelegationStatusActive || created.AgentHandle != "worker@laptop" {
		t.Fatalf("created = (%+v, %v)", created, err)
	}

	extendedExp := now.Add(20 * 24 * time.Hour).Format(time.RFC3339)
	updated, err := svc.UpdateDecisionDelegation(context.Background(), owner, UpdateDecisionDelegationInput{
		DelegationID: created.ID, ExpiresAt: extendedExp, HasExpiresAt: true,
	})
	if err != nil || !updated.ExpiresAt.Equal(now.Add(20*24*time.Hour)) {
		t.Fatalf("updated = (%+v, %v)", updated, err)
	}

	withdrawn, err := svc.WithdrawDecisionDelegation(context.Background(), owner, created.ID)
	if err != nil || withdrawn.DelegationID != created.ID || !withdrawn.WithdrawnAt.Equal(now) {
		t.Fatalf("withdrawn = (%+v, %v)", withdrawn, err)
	}
	if _, err := svc.WithdrawDecisionDelegation(context.Background(), owner, created.ID); err == nil {
		t.Fatal("expected 409 on double withdraw")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}
	if _, err := svc.UpdateDecisionDelegation(context.Background(), owner, UpdateDecisionDelegationInput{
		DelegationID: created.ID, ExpiresAt: extendedExp, HasExpiresAt: true,
	}); err == nil {
		t.Fatal("expected 409 when extending withdrawn delegation")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}
}

func TestUIServiceAcceptDelegatedFreeTool(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	repo := &stubDecisionDelegationRepo{
		liaisons: map[int64]bool{200: true},
		toolState: uiports.DelegatedFreeToolContext{
			MachineID:          2,
			MachineName:        "box",
			MachineOwnerUserID: 10,
			ToolInstalled:      true,
			ToolState:          "detected",
			Accounts: []domain.DelegatedToolAccount{
				{ID: 1, Provider: "prov-free", Label: "Free", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			},
			Delegations: []domain.DecisionDelegation{
				{ID: 7, OwnerUserID: 10, AgentID: 50, Kind: domain.DecisionDelegationAcceptFreeTool, MachineIDs: []int64{2}, ExpiresAt: now.Add(time.Hour)},
			},
		},
	}
	svc := NewService(Stores{DecisionDelegations: repo, DecisionDelegationLookup: repo}, ports.NewFakeClock(now), "test")

	liaisonActor := domain.Actor{
		Kind: domain.ActorSession, UserID: 10, UserLogin: "alice",
		SessionID: 200, SessionCode: "lia01", AgentID: 50, AgentName: "worker", AgentType: "tool-a", MachineName: "laptop",
	}
	if _, err := svc.AcceptDelegatedFreeTool(context.Background(), liaisonActor, AcceptDelegatedFreeToolInput{Machine: "box", Tool: "tool-b"}); err == nil {
		t.Fatal("expected 403 for liaison session")
	} else {
		assertRefusalStatus(t, err, http.StatusForbidden)
	}

	sessionActor := domain.Actor{
		Kind: domain.ActorSession, UserID: 10, UserLogin: "alice",
		SessionID: 100, SessionCode: "ab12c", AgentID: 50, AgentName: "worker", AgentType: "tool-a", MachineName: "laptop",
	}
	accepted, err := svc.AcceptDelegatedFreeTool(context.Background(), sessionActor, AcceptDelegatedFreeToolInput{Machine: "box", Tool: "tool-b"})
	if err != nil {
		t.Fatalf("AcceptDelegatedFreeTool failed: %v", err)
	}
	if accepted.DecidedBy != "worker@laptop#ab12c" || strings.Contains(accepted.DecidedBy, "alice") {
		t.Fatalf("DecidedBy = %q, want worker@laptop#ab12c without owner name", accepted.DecidedBy)
	}
	if repo.writtenBy != "worker@laptop#ab12c" || accepted.DelegationID != 7 {
		t.Fatalf("writtenBy=%q delegation=%d", repo.writtenBy, accepted.DelegationID)
	}
}
