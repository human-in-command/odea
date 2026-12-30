package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type httpDecisionDelegationStub struct {
	agents      map[int64]uiports.UIOwnedAgentRow
	machines    map[int64]domain.Machine
	delegations map[int64]uiports.DecisionDelegationViewRow
	nextID      int64
	toolState   uiports.DelegatedFreeToolContext
	writtenBy   string
}

var (
	_ uiports.DecisionDelegationRepository       = (*httpDecisionDelegationStub)(nil)
	_ uiports.DecisionDelegationLookupRepository = (*httpDecisionDelegationStub)(nil)
)

func (s *httpDecisionDelegationStub) ResolveDelegationAgentByID(_ context.Context, ownerUserID, agentID int64) (uiports.UIOwnedAgentRow, error) {
	row, ok := s.agents[agentID]
	if !ok || ownerUserID <= 0 {
		return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (s *httpDecisionDelegationStub) ResolveDelegationAgentByHandle(_ context.Context, ownerUserID int64, agentName, machineName string) (uiports.UIOwnedAgentRow, error) {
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

func (s *httpDecisionDelegationStub) ListOwnedMachinesByIDs(_ context.Context, ownerUserID int64, machineIDs []int64) ([]domain.Machine, error) {
	out := make([]domain.Machine, 0, len(machineIDs))
	for _, machineID := range machineIDs {
		if machine, ok := s.machines[machineID]; ok && machine.OwnerUserID == ownerUserID {
			out = append(out, machine)
		}
	}
	return out, nil
}

func (s *httpDecisionDelegationStub) IsLiaisonSession(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

func (s *httpDecisionDelegationStub) ListDecisionDelegations(_ context.Context, ownerUserID int64) ([]uiports.DecisionDelegationViewRow, error) {
	out := make([]uiports.DecisionDelegationViewRow, 0, len(s.delegations))
	for _, row := range s.delegations {
		if row.OwnerUserID == ownerUserID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *httpDecisionDelegationStub) GetDecisionDelegation(_ context.Context, ownerUserID, delegationID int64) (uiports.DecisionDelegationViewRow, error) {
	row, ok := s.delegations[delegationID]
	if !ok || row.OwnerUserID != ownerUserID {
		return uiports.DecisionDelegationViewRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (s *httpDecisionDelegationStub) CreateDecisionDelegationTx(_ context.Context, params uiports.CreateDecisionDelegationParams) (int64, error) {
	s.nextID++
	id := s.nextID
	if s.delegations == nil {
		s.delegations = make(map[int64]uiports.DecisionDelegationViewRow)
	}
	agent := s.agents[params.AgentID]
	refs := make([]uiports.DecisionDelegationMachineRef, 0, len(params.MachineIDs))
	for _, machineID := range params.MachineIDs {
		refs = append(refs, uiports.DecisionDelegationMachineRef{ID: machineID, Name: s.machines[machineID].Name})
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

func (s *httpDecisionDelegationStub) UpdateDecisionDelegationTx(_ context.Context, params uiports.UpdateDecisionDelegationParams) error {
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

func (s *httpDecisionDelegationStub) WithdrawDecisionDelegationTx(_ context.Context, ownerUserID, delegationID int64, now time.Time) (bool, error) {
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

func (s *httpDecisionDelegationStub) AcceptDelegatedFreeToolTx(
	_ context.Context,
	params uiports.DelegatedFreeToolTxParams,
	decide uiports.DelegatedFreeToolDecider,
) (uiports.DelegatedFreeToolWriteResult, error) {
	chosen, err := decide(s.toolState)
	if err != nil {
		return uiports.DelegatedFreeToolWriteResult{}, err
	}
	s.writtenBy = params.DecidedBy
	return uiports.DelegatedFreeToolWriteResult{
		MachineID:    s.toolState.MachineID,
		MachineName:  s.toolState.MachineName,
		Tool:         params.Tool,
		DecidedBy:    params.DecidedBy,
		DecidedAt:    params.Now,
		DelegationID: chosen.ID,
	}, nil
}

func sendDelegationRequest(mux *http.ServeMux, actor domain.Actor, method, target string, payload any) *httptest.ResponseRecorder {
	var bodyReader *bytes.Reader
	if payload != nil {
		raw, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, bodyReader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if actor.Kind != "" {
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestDecisionDelegationHTTPRoutesAndGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	stub := &httpDecisionDelegationStub{
		agents: map[int64]uiports.UIOwnedAgentRow{
			50: {ID: 50, Name: "worker", MachineName: "laptop"},
		},
		machines: map[int64]domain.Machine{
			2: {ID: 2, OwnerUserID: 10, Name: "box", Kind: "machine"},
		},
		toolState: uiports.DelegatedFreeToolContext{
			MachineID:          2,
			MachineName:        "box",
			MachineOwnerUserID: 10,
			ToolInstalled:      true,
			ToolState:          "detected",
			Accounts: []domain.DelegatedToolAccount{
				{ID: 1, Provider: "prov-free", Label: "Free Plan", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			},
			Delegations: []domain.DecisionDelegation{
				{ID: 1, OwnerUserID: 10, AgentID: 50, Kind: domain.DecisionDelegationAcceptFreeTool, MachineIDs: []int64{2}, ExpiresAt: now.Add(24 * time.Hour)},
			},
		},
	}
	var notifiedMachineID int64
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:   ports.NewFakeClock(now),
		DBReady: true,
		UI:      uiapp.NewService(uiapp.Stores{DecisionDelegations: stub, DecisionDelegationLookup: stub}, ports.NewFakeClock(now), "test"),
		NotifyMachineConfigChanged: func(_ context.Context, machineID int64) {
			notifiedMachineID = machineID
		},
	})

	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 10, UserLogin: "alice"}
	session := domain.Actor{
		Kind: domain.ActorSession, UserID: 10, UserLogin: "alice",
		SessionID: 100, SessionCode: "ab12c", AgentID: 50, AgentName: "worker", AgentType: "tool-a", MachineName: "laptop",
	}
	guest := domain.Actor{Kind: domain.ActorSession, UserID: 10, SessionID: 101, AgentType: "guest", GatewayID: 4}
	gateway := domain.Actor{Kind: domain.ActorGateway, UserID: 10, GatewayID: 4}
	exp := now.Add(7 * 24 * time.Hour).Format(time.RFC3339)

	for _, tc := range []struct {
		name  string
		actor domain.Actor
	}{
		{"session", session},
		{"guest", guest},
		{"gateway", gateway},
	} {
		t.Run("non-owner refused "+tc.name, func(t *testing.T) {
			recGrant := sendDelegationRequest(mux, tc.actor, http.MethodPost, "/api/v3/ui/decision-delegations", map[string]any{
				"agent": "worker@laptop", "kind": "accept_free_tool", "machine_ids": []int64{2}, "expires_at": exp,
			})
			if recGrant.Code != http.StatusForbidden {
				t.Fatalf("grant status = %d, want 403", recGrant.Code)
			}
			recPatch := sendDelegationRequest(mux, tc.actor, http.MethodPatch, "/api/v3/ui/decision-delegations/1", map[string]any{
				"expires_at": exp,
			})
			if recPatch.Code != http.StatusForbidden {
				t.Fatalf("patch status = %d, want 403", recPatch.Code)
			}
			recDel := sendDelegationRequest(mux, tc.actor, http.MethodDelete, "/api/v3/ui/decision-delegations/1", nil)
			if recDel.Code != http.StatusForbidden {
				t.Fatalf("delete status = %d, want 403", recDel.Code)
			}
		})
	}

	recChoices := sendDelegationRequest(mux, session, http.MethodPost, "/api/v3/ui/machines/choices", map[string]any{
		"machine_id": 2, "kind": "tool", "key": "tool-b", "state": "confirmed",
	})
	if recChoices.Code != http.StatusForbidden {
		t.Fatalf("POST /api/v3/ui/machines/choices as agent = %d, want 403", recChoices.Code)
	}

	recCreate := sendDelegationRequest(mux, owner, http.MethodPost, "/api/v3/ui/decision-delegations", map[string]any{
		"agent": "worker@laptop", "kind": "accept_free_tool", "machine_ids": []int64{2}, "expires_at": exp,
	})
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", recCreate.Code, recCreate.Body.String())
	}

	recList := sendDelegationRequest(mux, owner, http.MethodGet, "/api/v3/ui/decision-delegations", nil)
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), `"accept_free_tool"`) {
		t.Fatalf("list status = %d body=%s", recList.Code, recList.Body.String())
	}

	recAccept := sendDelegationRequest(mux, session, http.MethodPost, "/api/v3/machines/tools/accept", map[string]any{
		"machine": "box", "tool": "tool-b",
	})
	if recAccept.Code != http.StatusOK {
		t.Fatalf("accept status = %d body=%s", recAccept.Code, recAccept.Body.String())
	}
	var accepted apiv3.AcceptFreeToolResponse
	if err := json.Unmarshal(recAccept.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode accept response: %v", err)
	}
	if accepted.DecidedBy != "worker@laptop#ab12c" || strings.Contains(accepted.DecidedBy, "alice") {
		t.Fatalf("decided_by = %q, want worker@laptop#ab12c", accepted.DecidedBy)
	}
	if notifiedMachineID != 2 {
		t.Fatalf("NotifyMachineConfigChanged machineID = %d, want 2", notifiedMachineID)
	}

	recWithdraw := sendDelegationRequest(mux, owner, http.MethodDelete, "/api/v3/ui/decision-delegations/1", nil)
	if recWithdraw.Code != http.StatusOK {
		t.Fatalf("withdraw status = %d body=%s", recWithdraw.Code, recWithdraw.Body.String())
	}
}
