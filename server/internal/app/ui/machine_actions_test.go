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

type stubMachineActionsUIRepo struct {
	machines         map[int64]domain.Machine
	toolAccounts     map[int64]domain.ToolAccount
	globalMCPChoices map[string]string
	detectedMCPs     []string
	localAllowedMCPs *[]string
	sessionsEnded    int64
	lastRevokedBy    string
	lastReason       string
	lastMergeDstID   int64
	lastChoiceKind   string
	lastChoiceKey    string
	lastChoiceSt     string
	lastIgnoreKey    string
	lastIgnored      bool
}

var (
	_ uiports.MachineActionsRepository   = (*stubMachineActionsUIRepo)(nil)
	_ uiports.MachineInventoryRepository = (*stubMachineActionsUIRepo)(nil)
)

func (s *stubMachineActionsUIRepo) GetOwnedMachine(_ context.Context, machineID, ownerUserID int64) (domain.Machine, error) {
	m, ok := s.machines[machineID]
	if !ok || m.OwnerUserID != ownerUserID {
		return domain.Machine{}, domain.ErrNotFound
	}
	return m, nil
}

func (s *stubMachineActionsUIRepo) RevokeMachine(_ context.Context, _ int64, _ time.Time, revokedBy, reason string) (int64, error) {
	s.lastRevokedBy = revokedBy
	s.lastReason = reason
	return s.sessionsEnded, nil
}

func (s *stubMachineActionsUIRepo) WithdrawMachine(_ context.Context, _, _ int64, _ time.Time, revokedBy, reason string) (int64, error) {
	s.lastRevokedBy = revokedBy
	s.lastReason = reason
	return s.sessionsEnded, nil
}

func (s *stubMachineActionsUIRepo) MergeMachine(_ context.Context, _, dstMachineID, _ int64, _ time.Time, revokedBy, reason string) (int64, error) {
	s.lastMergeDstID = dstMachineID
	s.lastRevokedBy = revokedBy
	s.lastReason = reason
	return s.sessionsEnded, nil
}

func (s *stubMachineActionsUIRepo) GetOwnedToolAccountKey(_ context.Context, accountID, ownerUserID int64) (string, error) {
	acc, ok := s.toolAccounts[accountID]
	if !ok || acc.OwnerUserID != ownerUserID {
		return "", domain.ErrNotFound
	}
	return acc.Key, nil
}

func (s *stubMachineActionsUIRepo) DecideGlobalMCP(_ context.Context, _ int64, state string, _ time.Time, decidedBy string, decide uiports.GlobalMCPDecider) error {
	key, remove, err := decide(s.globalMCPChoices, s.detectedMCPs, s.localAllowedMCPs)
	if err != nil {
		return err
	}
	s.lastRevokedBy = decidedBy
	if s.globalMCPChoices == nil {
		s.globalMCPChoices = make(map[string]string)
	}
	if remove {
		delete(s.globalMCPChoices, key)
		return nil
	}
	s.globalMCPChoices[key] = state
	return nil
}

func (s *stubMachineActionsUIRepo) UpsertInventoryChoice(_ context.Context, _ int64, kind, key, state string, _ time.Time, decidedBy string) error {
	s.lastChoiceKind = kind
	s.lastChoiceKey = key
	s.lastChoiceSt = state
	s.lastRevokedBy = decidedBy
	if kind == "global_mcp" {
		if s.globalMCPChoices == nil {
			s.globalMCPChoices = make(map[string]string)
		}
		s.globalMCPChoices[key] = state
	}
	return nil
}

func (s *stubMachineActionsUIRepo) SetIgnoredRepository(_ context.Context, _ int64, key string, ignored bool, _ time.Time, ignoredBy string) error {
	s.lastIgnoreKey = key
	s.lastIgnored = ignored
	s.lastRevokedBy = ignoredBy
	return nil
}

func int64Ptr(v int64) *int64 { return &v }

func TestUIServiceRevokeWithdrawMergeMachine(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	retiredAt := now.Add(-time.Hour)
	repo := &stubMachineActionsUIRepo{
		sessionsEnded: 2,
		machines: map[int64]domain.Machine{
			1: {ID: 1, OwnerUserID: 7, Name: "alpha"},
			2: {ID: 2, OwnerUserID: 7, Name: "beta"},
			3: {ID: 3, OwnerUserID: 7, Name: "admin", IsOperator: true},
			4: {ID: 4, OwnerUserID: 7, Name: "retired", RetiredAt: &retiredAt},
		},
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	if _, err := svc.RevokeMachine(context.Background(), actor, 99, ""); err == nil {
		t.Fatal("expected 404 for unknown machine")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	revRes, err := svc.RevokeMachine(context.Background(), actor, 1, "  ")
	if err != nil || revRes.Machine != "alpha" || revRes.SessionsEnded != 2 || repo.lastReason != "Revoked by operator" {
		t.Fatalf("RevokeMachine = (%+v, %v), reason=%q", revRes, err, repo.lastReason)
	}

	if _, err := svc.WithdrawMachine(context.Background(), actor, 3, ""); err == nil {
		t.Fatal("expected 409 for operator machine withdraw")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}
	wdRes, err := svc.WithdrawMachine(context.Background(), actor, 1, "done")
	if err != nil || wdRes.RetiredAt != now || repo.lastReason != "done" {
		t.Fatalf("WithdrawMachine = (%+v, %v), reason=%q", wdRes, err, repo.lastReason)
	}

	if _, err := svc.MergeMachine(context.Background(), actor, 1, 1, ""); err == nil {
		t.Fatal("expected 422 for self-merge")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.MergeMachine(context.Background(), actor, 3, 2, ""); err == nil {
		t.Fatal("expected 409 for operator source merge")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}
	if _, err := svc.MergeMachine(context.Background(), actor, 1, 4, ""); err == nil {
		t.Fatal("expected 404 for retired target merge")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	if _, err := svc.MergeMachine(context.Background(), actor, 1, 3, ""); err == nil {
		t.Fatal("expected 409 for operator target merge")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}

	longReason := strings.Repeat("x", 350)
	mRes, err := svc.MergeMachine(context.Background(), actor, 1, 2, longReason)
	if err != nil || mRes.MergedInto != "beta" || repo.lastMergeDstID != 2 || len([]rune(repo.lastReason)) != 300 {
		t.Fatalf("MergeMachine = (%+v, %v), dst=%d, reasonLen=%d", mRes, err, repo.lastMergeDstID, len([]rune(repo.lastReason)))
	}
}

func TestUIServiceMachineChoiceAndDismissProject(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	retiredAt := now.Add(-time.Hour)
	repo := &stubMachineActionsUIRepo{
		machines: map[int64]domain.Machine{
			1: {ID: 1, OwnerUserID: 7, Name: "alpha"},
			2: {ID: 2, OwnerUserID: 7, Name: "retired", RetiredAt: &retiredAt},
		},
		toolAccounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Key: "acc-10"},
		},
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "bob"}

	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "invalid", State: "confirmed", Key: "k",
	}); err == nil {
		t.Fatal("expected 422 for invalid choice kind")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "repository", State: "confirmed", Key: "relative/path",
	}); err == nil {
		t.Fatal("expected 422 for relative repository path")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 2, Kind: "tool", State: "confirmed", Key: "claude",
	}); err == nil {
		t.Fatal("expected 404 for retired machine")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "tool_account", State: "confirmed", ToolAccountID: int64Ptr(99),
	}); err == nil {
		t.Fatal("expected 404 for unknown tool account")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}

	cRes, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "tool_account", State: "confirmed", ToolAccountID: int64Ptr(10),
	})
	if err != nil || cRes.Key != "acc-10" || repo.lastChoiceSt != "confirmed" {
		t.Fatalf("SetMachineChoice = (%+v, %v)", cRes, err)
	}

	if _, err := svc.SetMachineChoice(context.Background(), domain.Actor{Kind: domain.ActorSession, UserID: 7}, SetMachineChoiceParams{
		MachineID: 1, Kind: "tool", State: "removed", Key: "codex",
	}); err == nil {
		t.Fatal("expected 403 when agent tries to mark tool removed")
	} else {
		assertRefusalStatus(t, err, http.StatusForbidden)
	}
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "root", State: "removed", Key: "/tmp/work",
	}); err == nil {
		t.Fatal("expected 422 when marking non-tool kind removed")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	remRes, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "tool", State: "removed", Key: "codex",
	})
	if err != nil || remRes.State != "removed" || repo.lastChoiceSt != "removed" {
		t.Fatalf("SetMachineChoice(removed) = (%+v, %v)", remRes, err)
	}

	if _, err := svc.DismissMachineProject(context.Background(), actor, 1, "  ", nil); err == nil {
		t.Fatal("expected 422 for empty key")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	dRes, err := svc.DismissMachineProject(context.Background(), actor, 1, "my-repo", boolPtr(false))
	if err != nil || dRes.Ignored || dRes.Key != "my-repo" || repo.lastIgnored {
		t.Fatalf("DismissMachineProject = (%+v, %v)", dRes, err)
	}
}

func TestUIServiceGlobalMCPChoiceGuardrails(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	repo := &stubMachineActionsUIRepo{
		machines: map[int64]domain.Machine{
			1: {ID: 1, OwnerUserID: 7, Name: "alpha"},
		},
		detectedMCPs: []string{"host-notify", "other-mcp"},
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "bob"}

	// Undetected name rejected.
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "global_mcp", State: "confirmed", Key: "ghost", Confirm: true,
	}); err == nil {
		t.Fatal("expected 422 for undetected global_mcp")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}

	// First decision without confirm -> 409 listing refused detected servers.
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "global_mcp", State: "confirmed", Key: "host-notify", Confirm: false,
	}); err == nil {
		t.Fatal("expected 409 on first global_mcp decision without confirm")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
		if !strings.Contains(err.Error(), "other-mcp") {
			t.Fatalf("409 error must list refused server other-mcp, got: %v", err)
		}
	}

	// First decision with confirm=true persists.
	res, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "global_mcp", State: "confirmed", Key: "host-notify", Confirm: true,
	})
	if err != nil || res.Kind != "global_mcp" || res.Key != "host-notify" || res.State != "confirmed" {
		t.Fatalf("first confirmed = (%+v, %v)", res, err)
	}

	// Vanished server: cannot be re-confirmed, CAN be excluded without confirm.
	repo.detectedMCPs = []string{"other-mcp"}
	if _, err := svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "global_mcp", State: "confirmed", Key: "host-notify", Confirm: true,
	}); err == nil {
		t.Fatal("expected 422 when confirming vanished global_mcp")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	res, err = svc.SetMachineChoice(context.Background(), actor, SetMachineChoiceParams{
		MachineID: 1, Kind: "global_mcp", State: "excluded", Key: "host-notify", Confirm: false,
	})
	if err != nil || res.State != "excluded" {
		t.Fatalf("exclude vanished decision = (%+v, %v)", res, err)
	}
}

func TestUIServiceGlobalMCPRemoval(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	repo := &stubMachineActionsUIRepo{
		machines:         map[int64]domain.Machine{1: {ID: 1, OwnerUserID: 7, Name: "alpha"}},
		detectedMCPs:     []string{"host-notify"},
		globalMCPChoices: map[string]string{"host-notify": "confirmed", "vanished": "excluded"},
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "bob"}
	ctx := context.Background()

	// Remove one of several decisions, never a 409.
	if _, err := svc.RemoveGlobalMCPChoice(ctx, actor, 1, "host-notify", false); err != nil {
		t.Fatalf("remove one of several: %v", err)
	}
	if _, ok := repo.globalMCPChoices["host-notify"]; ok || len(repo.globalMCPChoices) != 1 {
		t.Fatalf("choices after first removal = %v", repo.globalMCPChoices)
	}
	// Removing the last decision turns the audit off: 409 until confirm.
	if _, err := svc.RemoveGlobalMCPChoice(ctx, actor, 1, "vanished", false); err == nil {
		t.Fatal("expected 409 when removing the last decision without confirm")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
		if !strings.Contains(err.Error(), "host-notify") {
			t.Fatalf("409 must list the servers that become allowed, got: %v", err)
		}
	}
	if len(repo.globalMCPChoices) != 1 {
		t.Fatalf("a refused removal must keep the row, choices = %v", repo.globalMCPChoices)
	}
	// Confirmed, it removes even a vanished name.
	if _, err := svc.RemoveGlobalMCPChoice(ctx, actor, 1, "vanished", true); err != nil {
		t.Fatalf("remove last vanished with confirm: %v", err)
	}
	if len(repo.globalMCPChoices) != 0 {
		t.Fatalf("choices after last removal = %v, want empty", repo.globalMCPChoices)
	}
	// Removing an unknown name stays a quiet success.
	if _, err := svc.RemoveGlobalMCPChoice(ctx, actor, 1, "never-seen", false); err != nil {
		t.Fatalf("remove unknown: %v", err)
	}
	// A blank key is refused.
	if _, err := svc.RemoveGlobalMCPChoice(ctx, actor, 1, "  ", false); err == nil {
		t.Fatal("expected 422 for blank key")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
}

func TestUIServiceGlobalMCPFirstDecisionWithFileAudit(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	fileList := []string{"other-mcp"}
	repo := &stubMachineActionsUIRepo{
		machines:         map[int64]domain.Machine{1: {ID: 1, OwnerUserID: 7, Name: "alpha"}},
		detectedMCPs:     []string{"host-notify", "other-mcp"},
		localAllowedMCPs: &fileList,
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "bob"}
	ctx := context.Background()

	// The file already audits: excluding needs no start-up confirmation.
	if _, err := svc.SetMachineChoice(ctx, actor, SetMachineChoiceParams{MachineID: 1, Kind: "global_mcp", State: "excluded", Key: "host-notify"}); err != nil {
		t.Fatalf("exclude with file audit on: %v", err)
	}
	// Allowing still answers 409.
	if _, err := svc.SetMachineChoice(ctx, actor, SetMachineChoiceParams{MachineID: 1, Kind: "global_mcp", State: "confirmed", Key: "other-mcp"}); err == nil {
		t.Fatal("expected 409 on allow without confirm")
	} else {
		assertRefusalStatus(t, err, http.StatusConflict)
	}
}

func TestUIServiceGlobalMCPLastRemovalWithFileAuditIsFree(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	fileList := []string{"other-mcp"}
	repo := &stubMachineActionsUIRepo{
		machines:         map[int64]domain.Machine{1: {ID: 1, OwnerUserID: 7, Name: "alpha"}},
		detectedMCPs:     []string{"host-notify"},
		globalMCPChoices: map[string]string{"host-notify": "excluded"},
		localAllowedMCPs: &fileList,
	}
	svc := NewService(Stores{MachineActions: repo, MachineInventory: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "bob"}
	if _, err := svc.RemoveGlobalMCPChoice(context.Background(), actor, 1, "host-notify", false); err != nil {
		t.Fatalf("remove last with file audit on: %v", err)
	}
	if len(repo.globalMCPChoices) != 0 {
		t.Fatalf("choices = %v, want empty", repo.globalMCPChoices)
	}
}
