package toolaccounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"

	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

type lot1aOrchRepo struct {
	memoryMachineAccess
	levelChoices []domain.LevelModelChoice
	hidden       []domain.HiddenNewerModel
	toolaccountsports.ActionRepository
	toolaccountsports.LaunchRepository
	toolaccountsports.ConnectorConfigRepository
	toolaccountsports.ToolAccountRepository
	toolaccountsports.QuotaArbitrationRepository
	toolaccountsports.ToolConnectionRepository
	toolaccountsports.OrchestrationLevelRepository
	toolaccountsports.InstallationRepository

	installations []domain.Installation
	choices       []domain.InventoryChoice
	toolAccounts  []domain.ToolAccount
	quotas        []domain.QuotaWindow
	liaisonIDs    map[int64]bool
	postedThreads []int64
	lineages      map[int64][]int64
	termStates    map[int64]domain.SessionTerminationState
	spawnActions  map[int64]domain.Action
	// aliveChainLaunch, when set, is the alive chain launch FindAliveChainLaunch
	// returns (#1007 C tests).
	aliveChainLaunch *domain.Action
	handoffs         map[int64]domain.Handoff

	createdActions  []domain.Action
	removedSessions []int64
	nextActionID    int64
}

func (r *lot1aOrchRepo) ListInstallationsByMachine(_ context.Context, _ int64) ([]domain.Installation, error) {
	return r.installations, nil
}

func (r *lot1aOrchRepo) ListInventoryChoicesByMachine(_ context.Context, _ int64) ([]domain.InventoryChoice, error) {
	return r.choices, nil
}

func (r *lot1aOrchRepo) ListInventoryChoicesByMachines(context.Context, []int64) (map[int64][]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *lot1aOrchRepo) ListToolAccountsByOwner(_ context.Context, _ int64) ([]domain.ToolAccount, error) {
	return r.toolAccounts, nil
}

func (r *lot1aOrchRepo) ListQuotasByOwner(_ context.Context, _ int64) ([]domain.QuotaWindow, error) {
	return r.quotas, nil
}

func (r *lot1aOrchRepo) UpsertInstallation(_ context.Context, inst domain.Installation) (domain.Installation, error) {
	if inst.ID == 0 {
		inst.ID = 900
	}
	return inst, nil
}

func (r *lot1aOrchRepo) CreateAction(_ context.Context, act domain.Action) (domain.Action, error) {
	r.nextActionID++
	if act.ID == 0 {
		act.ID = r.nextActionID
	}
	r.createdActions = append(r.createdActions, act)
	return act, nil
}

type lot1aMachineRepo struct {
	machines map[string]domain.Machine
}

func (r *lot1aMachineRepo) ListMachines(_ context.Context, _ int64, _ bool) ([]domain.Machine, error) {
	return nil, nil
}

type lot1aSessionRepo struct {
	toolaccountsports.SessionStore
	sessions map[int64]domain.SessionDetail
	closed   map[int64]apiv3.SessionEndReason
}

func (r *lot1aSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s, ok := r.sessions[id]; ok {
		return s, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func assertRefusal(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected refusal %d/%s, got nil", wantStatus, wantCode)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal (%d/%s), got %T: %v", wantStatus, wantCode, err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("got refusal %d/%s (%s), want %d/%s", ref.HTTPStatus(), ref.Code, ref.Why, wantStatus, wantCode)
	}
}

// On a ClientZDR project, ForProject + InstallationsForProject exclude unmarked
// installations fail-closed; when a ZDR-marked account is present, only its models remain.
func TestArbitrationBoardZDRFilteringCases(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	clk := &stubClock{now: now}
	repo := &lot1aOrchRepo{
		toolAccounts: []domain.ToolAccount{
			{ID: 1, OwnerUserID: 1, Provider: "anthropic", ZDR: domain.ZDRMarkYes},
		},
	}
	svc := NewService(stubTxManager{}, lot1aStores(repo),
		&lot1aMachineRepo{machines: map[string]domain.Machine{}},
		&lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{}}, &recordingEventBus{}, clk)

	client := domain.ProjectMarks{ClientZDR: true}
	usable := domain.InstallationsForProject([]domain.Installation{{ID: 1, MachineID: 10, Tool: "codex"}}, repo.toolAccounts, client)
	if len(usable) != 0 {
		t.Fatalf("all-unmarked installations: usable = %+v, want none", usable)
	}

	insts := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "codex"},
		{ID: 2, MachineID: 10, Tool: "claude-code"},
	}
	board, err := svc.loadArbitrationBoard(ctx, 1, insts, false)
	if err != nil {
		t.Fatal(err)
	}
	usable = domain.InstallationsForProject(insts, board.toolAccounts, client)
	if len(usable) != 1 || usable[0].Tool != "claude-code" {
		t.Fatalf("usable = %+v, want [claude-code]", usable)
	}
	board.arb = board.arb.ForProject(client, board.toolAccounts)
	board.models = domain.ModelsOffered(board.models, usable, board.toolAccounts, client, true)
	if len(board.models) == 0 {
		t.Fatal("want ZDR-marked models on claude-code/anthropic")
	}
	for _, m := range board.models {
		if m.Account != "anthropic" {
			t.Fatalf("offered model %+v is not on the ZDR-marked account", m)
		}
	}
	choice, _ := board.pick(domain.StandardRank)
	if choice == nil || choice.Model.Account != "anthropic" {
		t.Fatalf("pick = %+v, want anthropic ZDR model", choice)
	}
}

func (*lot1aOrchRepo) GetActionByID(context.Context, int64) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}
