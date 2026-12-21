package machines

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type proposalHTTPStubRepo struct {
	isLiaison        bool
	target           machinesports.ProposalMachineTarget
	targetErr        error
	choices          []machinesports.RepoApprovalInventoryChoiceRow
	upsertRes        machinesports.ProposedRepoUpsertResult
	upsertCalls      int
	lastRequestedKey string
}

func (r *proposalHTTPStubRepo) GetMachineOwnerUserID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}
func (r *proposalHTTPStubRepo) FindActiveMachineForApproval(context.Context, int64, string, int64) (machinesports.MachineOwnerTarget, error) {
	return machinesports.MachineOwnerTarget{}, domain.ErrNotFound
}
func (r *proposalHTTPStubRepo) GetRepositoryInventoryChoiceState(context.Context, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (r *proposalHTTPStubRepo) ListIgnoredRepoKeysForMachine(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *proposalHTTPStubRepo) FindInstallationForRepoApproval(context.Context, int64, string) (machinesports.MachineInstallationCapsRow, error) {
	return machinesports.MachineInstallationCapsRow{}, domain.ErrNotFound
}
func (r *proposalHTTPStubRepo) UpdateInstallationCapabilities(context.Context, int64, []byte) error {
	return nil
}
func (r *proposalHTTPStubRepo) ListOwnedActiveMachineNames(context.Context, int64) ([]machinesports.OwnedMachineNameRow, error) {
	return nil, nil
}
func (r *proposalHTTPStubRepo) ListInventoryChoicesForMachines(context.Context, []int64) ([]machinesports.RepoApprovalInventoryChoiceRow, error) {
	return r.choices, nil
}
func (r *proposalHTTPStubRepo) ListIgnoredReposForMachines(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}
func (r *proposalHTTPStubRepo) ListInstallationsCapsForMachines(context.Context, []int64) ([]machinesports.MachineInstallationCapsRow, error) {
	return nil, nil
}
func (r *proposalHTTPStubRepo) IsLiaisonSession(context.Context, int64) (bool, error) {
	return r.isLiaison, nil
}
func (r *proposalHTTPStubRepo) FindMachineByOwnerAndNameForProposal(context.Context, int64, string) (machinesports.ProposalMachineTarget, error) {
	return r.target, r.targetErr
}
func (r *proposalHTTPStubRepo) UpsertProposedRepositoryChoice(
	_ context.Context,
	_ int64,
	canonicalKey string,
	requestedName *string,
	now time.Time,
	_ string,
) (machinesports.ProposedRepoUpsertResult, error) {
	r.upsertCalls++
	r.lastRequestedKey = canonicalKey
	if r.upsertRes.State != "" {
		return r.upsertRes, nil
	}
	ts := now
	return machinesports.ProposedRepoUpsertResult{
		Updated:       true,
		State:         "detected",
		RequestedAt:   &ts,
		RequestedName: requestedName,
	}, nil
}

type proposalHTTPStubBus struct {
	events []ports.Event
}

func (b *proposalHTTPStubBus) Publish(_ context.Context, _ string, ev ports.Event) error {
	b.events = append(b.events, ev)
	return nil
}
func (b *proposalHTTPStubBus) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

func TestHandleProposeRepository_AuthAndLifecycle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	newMux := func(repo *proposalHTTPStubRepo, bus ports.EventBus) (*http.ServeMux, *Handler) {
		mux := http.NewServeMux()
		svc := machinesapp.NewService(machinesapp.Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		h := Register(mux, Deps{
			Clock:    clk,
			Logger:   logger,
			EventBus: bus,
			DBReady:  true,
			Machines: svc,
		})
		return mux, h
	}

	call := func(mux *http.ServeMux, actor *domain.Actor, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v3/projects/propose", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if actor != nil {
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, *actor))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	t.Run("auth refuses non-personal-session actors", func(t *testing.T) {
		repo := &proposalHTTPStubRepo{}
		mux, _ := newMux(repo, nil)
		for _, tc := range []struct {
			name   string
			actor  *domain.Actor
			status int
		}{
			{"anonymous", nil, http.StatusUnauthorized},
			{"machine without session", &domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 2, MachineName: "box"}, http.StatusForbidden},
			{"operator", &domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.StatusForbidden},
			{"gateway", &domain.Actor{Kind: domain.ActorGateway, UserID: 1, GatewayID: 4}, http.StatusForbidden},
		} {
			rec := call(mux, tc.actor, `{"path":"/srv/work/app"}`)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), string(apiv3.CodeAccessDenied)) {
				t.Fatalf("%s: status=%d body=%s, want %d access_denied", tc.name, rec.Code, rec.Body.String(), tc.status)
			}
		}
	})

	t.Run("pending proposal records in store and publishes event", func(t *testing.T) {
		repo := &proposalHTTPStubRepo{
			target: machinesports.ProposalMachineTarget{
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: 7,
				Kind:        "machine",
			},
			choices: []machinesports.RepoApprovalInventoryChoiceRow{
				{MachineID: 10, Kind: "root", Key: "/srv/work", State: "confirmed", DecidedAt: now},
			},
		}
		bus := &proposalHTTPStubBus{}
		mux, h := newMux(repo, bus)
		actor := domain.Actor{
			Kind:        domain.ActorSession,
			UserID:      7,
			MachineID:   10,
			MachineName: "devbox",
			SessionID:   55,
			AgentName:   "dev",
			AgentType:   "gemini",
		}
		rec := call(mux, &actor, `{"path":"/srv/work/odea/","name":"Odea Repo"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp proposeRepositoryResponseJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Status != domain.RepoProposalStatusPending || resp.State != domain.RepoProposalStateDetected || resp.Key != "/srv/work/odea" || resp.Name != "Odea Repo" || resp.RequestedAt == nil {
			t.Fatalf("unexpected response: %+v", resp)
		}
		if len(bus.events) != 1 || bus.events[0].Type != "repository.approval_requested" || bus.events[0].Channel != httpx.UIUserEventChannel(7) {
			t.Fatalf("unexpected published events: %+v", bus.events)
		}
		if got := h.refusedRepos.listAll(); len(got) != 1 || got[0].Key != "/srv/work/odea" || got[0].Name != "Odea Repo" {
			t.Fatalf("unexpected refusedRepos entries: %+v", got)
		}
	})

	t.Run("already confirmed returns 200 without event", func(t *testing.T) {
		repo := &proposalHTTPStubRepo{
			target: machinesports.ProposalMachineTarget{
				MachineID:   10,
				MachineName: "devbox",
				OwnerUserID: 7,
				Kind:        "machine",
			},
			choices: []machinesports.RepoApprovalInventoryChoiceRow{
				{MachineID: 10, Kind: "root", Key: "/srv/work", State: "confirmed", DecidedAt: now},
				{MachineID: 10, Kind: "repository", Key: "/srv/work/odea", State: "confirmed", DecidedAt: now},
			},
		}
		bus := &proposalHTTPStubBus{}
		mux, h := newMux(repo, bus)
		actor := domain.Actor{
			Kind:        domain.ActorSession,
			UserID:      7,
			MachineID:   10,
			MachineName: "devbox",
			SessionID:   55,
			AgentType:   "gemini",
		}
		rec := call(mux, &actor, `{"path":"/srv/work/odea"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var resp proposeRepositoryResponseJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Status != domain.RepoProposalStatusAlreadyConfirmed || resp.State != domain.RepoProposalStateConfirmed {
			t.Fatalf("unexpected response: %+v", resp)
		}
		if len(bus.events) != 0 || len(h.refusedRepos.listAll()) != 0 || repo.upsertCalls != 0 {
			t.Fatalf("expected no event/refusedRepo/upsert on already_confirmed")
		}
	})
}
