package ui

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubToolAccountUIRepo struct {
	accounts      map[int64]domain.ToolAccount
	parallel      []domain.ToolAccount
	attachMachine string
	billingRes    uiports.SetToolAccountBillingTierResult
	billingErr    error

	lastAttached       uiports.AttachToolAccountParams
	lastDetachedMach   string
	lastChoiceKind     string
	lastChoiceState    string
	lastPreferredTool  string
	lastBillingParams  uiports.SetToolAccountBillingTierParams
	lastSuspendedParam uiports.SetToolAccountSuspendedParams
	suspendedParams    []uiports.SetToolAccountSuspendedParams
	lastEndedParams    uiports.EndToolAccountParams
}

func (s *stubToolAccountUIRepo) GetToolAccountKeyAndProvider(_ context.Context, accountID, ownerUserID int64) (string, string, error) {
	acc, ok := s.accounts[accountID]
	if !ok || acc.OwnerUserID != ownerUserID {
		return "", "", domain.ErrNotFound
	}
	return acc.Key, acc.Provider, nil
}

func (s *stubToolAccountUIRepo) GetToolAccountProvider(_ context.Context, accountID, ownerUserID int64) (string, error) {
	acc, ok := s.accounts[accountID]
	if !ok || acc.OwnerUserID != ownerUserID {
		return "", domain.ErrNotFound
	}
	return acc.Provider, nil
}

func (s *stubToolAccountUIRepo) AttachToolAccountAlias(_ context.Context, params uiports.AttachToolAccountParams) (string, error) {
	s.lastAttached = params
	if s.attachMachine != "" {
		return s.attachMachine, nil
	}
	return "ui", nil
}

func (s *stubToolAccountUIRepo) DetachToolAccountAlias(_ context.Context, _, _ int64, machine string) error {
	s.lastDetachedMach = machine
	return nil
}

func (s *stubToolAccountUIRepo) ToolAccountExists(_ context.Context, accountID, ownerUserID int64) (bool, error) {
	acc, ok := s.accounts[accountID]
	return ok && acc.OwnerUserID == ownerUserID, nil
}

func (s *stubToolAccountUIRepo) SetToolAccountChoice(_ context.Context, _ int64, kind, state string, _ time.Time, _ string) error {
	s.lastChoiceKind = kind
	s.lastChoiceState = state
	return nil
}

func (s *stubToolAccountUIRepo) GetToolAccountCandidate(_ context.Context, accountID, ownerUserID int64) (domain.ToolAccount, error) {
	acc, ok := s.accounts[accountID]
	if !ok || acc.OwnerUserID != ownerUserID {
		return domain.ToolAccount{}, domain.ErrNotFound
	}
	return acc, nil
}

func (s *stubToolAccountUIRepo) ListParallelToolAccounts(context.Context, int64, int64, string) ([]domain.ToolAccount, error) {
	return s.parallel, nil
}

func (s *stubToolAccountUIRepo) UpdateToolAccountPreferredTool(_ context.Context, _, _ int64, preferredTool string) error {
	s.lastPreferredTool = preferredTool
	return nil
}

func (s *stubToolAccountUIRepo) SetToolAccountBillingTier(_ context.Context, params uiports.SetToolAccountBillingTierParams) (uiports.SetToolAccountBillingTierResult, error) {
	s.lastBillingParams = params
	if s.billingErr != nil {
		return uiports.SetToolAccountBillingTierResult{}, s.billingErr
	}
	if _, ok := s.accounts[params.AccountID]; !ok {
		return uiports.SetToolAccountBillingTierResult{}, domain.ErrNotFound
	}
	return s.billingRes, nil
}

func (s *stubToolAccountUIRepo) SetToolAccountSuspendedChoice(_ context.Context, params uiports.SetToolAccountSuspendedParams) error {
	s.lastSuspendedParam = params
	s.suspendedParams = append(s.suspendedParams, params)
	return nil
}

func (s *stubToolAccountUIRepo) EndToolAccount(_ context.Context, params uiports.EndToolAccountParams) (uiports.EndToolAccountResult, error) {
	s.lastEndedParams = params
	if _, ok := s.accounts[params.AccountID]; !ok {
		return uiports.EndToolAccountResult{}, domain.ErrNotFound
	}
	return uiports.EndToolAccountResult{AccountID: params.AccountID, EndedAt: params.EndedAt}, nil
}

func boolPtr(v bool) *bool { return &v }

func assertRefusalStatus(t *testing.T, err error, wantStatus int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with status %d, got nil", wantStatus)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal, got %T (%v)", err, err)
	}
	if ref.HTTPStatus() != wantStatus {
		t.Fatalf("refusal status = %d, want %d (%v)", ref.HTTPStatus(), wantStatus, err)
	}
}

func TestUIServiceAttachAndDetachToolAccount(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		attachMachine: "workstation",
		accounts: map[int64]domain.ToolAccount{
			1: {ID: 1, OwnerUserID: 7, Provider: "anthropic", Key: "acc-1"},
			2: {ID: 2, OwnerUserID: 7, Provider: "anthropic", Key: "acc-2"},
			3: {ID: 3, OwnerUserID: 7, Provider: "openai", Key: "acc-3"},
		},
	}
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	if _, err := svc.AttachToolAccount(context.Background(), actor, 1, 1); err == nil {
		t.Fatal("expected self-attach refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.AttachToolAccount(context.Background(), actor, 99, 2); err == nil {
		t.Fatal("expected missing source refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	if _, err := svc.AttachToolAccount(context.Background(), actor, 1, 3); err == nil {
		t.Fatal("expected provider mismatch refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}

	res, err := svc.AttachToolAccount(context.Background(), actor, 1, 2)
	if err != nil {
		t.Fatalf("AttachToolAccount: %v", err)
	}
	if res.Machine != "workstation" || res.TargetAccountID != 2 || repo.lastAttached.SetByUser != "alice" {
		t.Fatalf("unexpected attach result: %+v, params=%+v", res, repo.lastAttached)
	}

	if _, err := svc.DetachToolAccount(context.Background(), actor, 1, "  "); err == nil {
		t.Fatal("expected empty machine refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	mach, err := svc.DetachToolAccount(context.Background(), actor, 1, " workstation ")
	if err != nil || mach != "workstation" || repo.lastDetachedMach != "workstation" {
		t.Fatalf("DetachToolAccount = (%q, %v), want workstation", mach, err)
	}
}

func TestUIServiceToolAccountChoicesAndPreferredTool(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		accounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Label: "work", Key: "k10"},
		},
	}
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo, Launch: &stubUILaunchRepo{}}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	if _, err := svc.SetToolAccountManualOnly(context.Background(), actor, 10, nil); err == nil {
		t.Fatal("expected nil manual_only refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.SetToolAccountAutoPick(context.Background(), actor, 99, boolPtr(true)); err == nil {
		t.Fatal("expected 404 for unknown account")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}

	got, err := svc.SetToolAccountManualOnly(context.Background(), actor, 10, boolPtr(true))
	if err != nil || !got || repo.lastChoiceKind != "manual_only" || repo.lastChoiceState != "confirmed" {
		t.Fatalf("SetToolAccountManualOnly = (%v, %v), choice=(%s,%s)", got, err, repo.lastChoiceKind, repo.lastChoiceState)
	}
	got, err = svc.SetToolAccountAutoPick(context.Background(), actor, 10, boolPtr(false))
	if err != nil || got || repo.lastChoiceKind != "auto_pick" || repo.lastChoiceState != "excluded" {
		t.Fatalf("SetToolAccountAutoPick = (%v, %v), choice=(%s,%s)", got, err, repo.lastChoiceKind, repo.lastChoiceState)
	}

	if _, err := svc.SetToolAccountPreferredTool(context.Background(), actor, 10, strings.Repeat("a", 41)); err == nil {
		t.Fatal("expected overlong preferred_tool refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	if _, err := svc.SetToolAccountPreferredTool(context.Background(), actor, 99, "claude"); err == nil {
		t.Fatal("expected 404 for unknown account")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	tool, err := svc.SetToolAccountPreferredTool(context.Background(), actor, 10, "claude")
	if err != nil || tool != "claude-code" || repo.lastPreferredTool != "claude-code" {
		t.Fatalf("SetToolAccountPreferredTool = (%q, %v), want claude-code", tool, err)
	}
}

func TestUIServiceBillingTierAndSuspended(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		accounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Provider: "openai", Key: "k10"},
		},
		billingRes: uiports.SetToolAccountBillingTierResult{
			AccountID:     10,
			DetectedTier:  domain.BillingTierPaid,
			Override:      domain.BillingTierFree,
			EffectiveTier: domain.BillingTierFree,
			OverrideAt:    &now,
		},
	}
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	if _, err := svc.SetToolAccountBillingTier(context.Background(), actor, 99, domain.BillingTierFree); err == nil {
		t.Fatal("expected 404 for unknown account")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	tierRes, err := svc.SetToolAccountBillingTier(context.Background(), actor, 10, domain.BillingTierFree)
	if err != nil || tierRes.EffectiveTier != domain.BillingTierFree || repo.lastBillingParams.Now != now {
		t.Fatalf("SetToolAccountBillingTier = (%+v, %v)", tierRes, err)
	}

	if _, err := svc.SetToolAccountSuspended(context.Background(), actor, 10, nil); err == nil {
		t.Fatal("expected nil suspended refusal")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	suspRes, err := svc.SetToolAccountSuspended(context.Background(), actor, 10, boolPtr(true))
	if err != nil || !suspRes.Suspended || suspRes.AccountID != 10 || suspRes.Provider != "openai" ||
		repo.lastSuspendedParam.AccountID != 10 || repo.lastSuspendedParam.State != "confirmed" {
		t.Fatalf("SetToolAccountSuspended = (%+v, %v), param=%+v", suspRes, err, repo.lastSuspendedParam)
	}

	agent := domain.Actor{Kind: domain.ActorSession, UserID: 7}
	if _, err := svc.EndToolAccount(context.Background(), agent, 10); err == nil {
		t.Fatal("expected 403 when agent tries to end subscription")
	} else {
		assertRefusalStatus(t, err, http.StatusForbidden)
	}
	if _, err := svc.EndToolAccount(context.Background(), actor, 99); err == nil {
		t.Fatal("expected 404 for unknown account end")
	} else {
		assertRefusalStatus(t, err, http.StatusNotFound)
	}
	endRes, err := svc.EndToolAccount(context.Background(), actor, 10)
	if err != nil || endRes.AccountID != 10 || endRes.EndedAt != now || repo.lastEndedParams.EndedBy != "alice" {
		t.Fatalf("EndToolAccount = (%+v, %v), params=%+v", endRes, err, repo.lastEndedParams)
	}
}

func TestUIServiceSetToolAccountSuspendedTargetsSingleSubscription(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		accounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Label: "Claude Max", Key: "k10"},
			11: {ID: 11, OwnerUserID: 7, Provider: "anthropic", Label: "Anthropic API", Key: "k11"},
			12: {ID: 12, OwnerUserID: 7, Provider: "anthropic", Label: "Anthropic Alt", Key: "k12"},
		},
	}
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	resA, err := svc.SetToolAccountSuspended(context.Background(), actor, 10, boolPtr(true))
	if err != nil || resA.AccountID != 10 || !resA.Suspended || resA.Provider != "anthropic" {
		t.Fatalf("suspend A = (%+v, %v)", resA, err)
	}
	if _, err := svc.SetToolAccountSuspended(context.Background(), actor, 10, boolPtr(false)); err != nil {
		t.Fatalf("resume A: %v", err)
	}
	resB, err := svc.SetToolAccountSuspended(context.Background(), actor, 11, boolPtr(true))
	if err != nil || resB.AccountID != 11 || !resB.Suspended || resB.Provider != "anthropic" {
		t.Fatalf("suspend B = (%+v, %v)", resB, err)
	}
	if len(repo.suspendedParams) != 3 {
		t.Fatalf("expected 3 writes, got %d", len(repo.suspendedParams))
	}
	want := []struct {
		id    int64
		state string
	}{{10, "confirmed"}, {10, "excluded"}, {11, "confirmed"}}
	for i, w := range want {
		got := repo.suspendedParams[i]
		if got.AccountID != w.id || got.State != w.state || got.OwnerUserID != 7 || got.DecidedBy != "alice" {
			t.Fatalf("write[%d] = %+v, want id=%d state=%s", i, got, w.id, w.state)
		}
	}
}

// A second account on a tool is refused unless the installations of that tool
// declare that it runs several accounts at once.
func TestUIServicePreferredToolFollowsDeclaredParallelAccounts(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	otherAccount := []domain.ToolAccount{{ID: 11, Provider: "openai", Label: "other", Key: "k11"}}
	install := func(caps string) uiports.LaunchInstallationRow {
		return uiports.LaunchInstallationRow{Installation: domain.Installation{Tool: "opencode", Capabilities: []byte(caps)}}
	}
	cases := []struct {
		name    string
		rows    []uiports.LaunchInstallationRow
		refused bool
	}{
		{"declared parallel", []uiports.LaunchInstallationRow{install(`{"parallel_accounts":true}`)}, false},
		{"declared single", []uiports.LaunchInstallationRow{install(`{"parallel_accounts":false}`)}, true},
		{"connector does not say", []uiports.LaunchInstallationRow{install(`{}`)}, true},
		{"no installation of the tool", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubToolAccountUIRepo{
				accounts: map[int64]domain.ToolAccount{10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Key: "k10"}},
				parallel: otherAccount,
			}
			svc := NewService(Stores{ToolAccountPrefs: repo, Launch: &stubUILaunchRepo{installations: tc.rows}}, ports.NewFakeClock(now), "test")
			_, err := svc.SetToolAccountPreferredTool(context.Background(), actor, 10, "opencode")
			if tc.refused {
				assertRefusalStatus(t, err, http.StatusConflict)
				return
			}
			if err != nil {
				t.Fatalf("SetToolAccountPreferredTool refused: %v", err)
			}
		})
	}
}
