package ui

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubToolAccountUIRepo struct {
	accounts      map[int64]domain.ToolAccount
	parallel      []domain.ToolAccount
	attachMachine string
	billingRes    uiports.SetToolAccountBillingTierResult
	billingErr    error

	lastAttached      uiports.AttachToolAccountParams
	lastDetachedMach  string
	lastChoiceKind    string
	lastChoiceState   string
	lastPreferredTool string
	lastPromptCache   map[int64]string
	connectedTools    map[int64][]string
	lastBillingParams uiports.SetToolAccountBillingTierParams
	suspendedParams   []uiports.SetToolAccountSuspendedParams
	keyTerms          []domain.KeyTerms
	lastEndedParams   uiports.EndToolAccountParams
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

func (s *stubToolAccountUIRepo) SetToolAccountChoice(_ context.Context, _ int64, kind, state string, _ time.Time, _ string) error {
	s.lastChoiceKind = kind
	s.lastChoiceState = state
	return nil
}

func (s *stubToolAccountUIRepo) ListToolAccountsByOwner(_ context.Context, ownerUserID int64) ([]domain.ToolAccount, error) {
	var owned []domain.ToolAccount
	for _, acc := range s.accounts {
		if acc.OwnerUserID == ownerUserID {
			owned = append(owned, acc)
		}
	}
	return owned, nil
}

func (s *stubToolAccountUIRepo) WithinTx(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (s *stubToolAccountUIRepo) WithinTxOptions(ctx context.Context, _ ports.TxOptions, run func(context.Context) error) error {
	return run(ctx)
}

func (s *stubToolAccountUIRepo) ListQuotasByOwner(context.Context, int64) ([]domain.QuotaWindow, error) {
	return nil, nil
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

func (s *stubToolAccountUIRepo) SetToolAccountKeyTerms(_ context.Context, _, _ int64, terms domain.KeyTerms) error {
	s.keyTerms = append(s.keyTerms, terms)
	return nil
}

func (s *stubToolAccountUIRepo) UpdateToolAccountPreferredTool(_ context.Context, _, _ int64, preferredTool string) error {
	s.lastPreferredTool = preferredTool
	return nil
}

func (s *stubToolAccountUIRepo) ListToolAccountConnectedTools(_ context.Context, accountID, _ int64) ([]string, error) {
	return s.connectedTools[accountID], nil
}

func (s *stubToolAccountUIRepo) UpdateToolAccountPromptCacheTTL(_ context.Context, accountID, _ int64, ttl string) error {
	if s.lastPromptCache == nil {
		s.lastPromptCache = map[int64]string{}
	}
	s.lastPromptCache[accountID] = ttl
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
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo, ToolAccountModes: repo, Tx: repo, Launch: &stubUILaunchRepo{}}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	assertRefusalStatus(t, svc.SetToolAccountMode(context.Background(), actor, 10, "off"), http.StatusUnprocessableEntity)
	assertRefusalStatus(t, svc.SetToolAccountMode(context.Background(), actor, 99, apiv3.SubscriptionModeManual), http.StatusNotFound)
	err := svc.SetToolAccountMode(context.Background(), actor, 10, apiv3.SubscriptionModeManual)
	if err != nil || repo.lastChoiceKind != "manual_only" || repo.lastChoiceState != "confirmed" {
		t.Fatalf("manual = %v, choice=(%s,%s)", err, repo.lastChoiceKind, repo.lastChoiceState)
	}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 7}
	assertRefusalStatus(t, svc.SetToolAccountMode(context.Background(), agent, 10, apiv3.SubscriptionModeAuto), http.StatusForbidden)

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

func TestUIServiceToolAccountPromptCacheTTL(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		accounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, Label: "Sub A", Key: "ka"},
			11: {ID: 11, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, Label: "Sub B", Key: "kb"},
			12: {ID: 12, OwnerUserID: 7, Provider: "openai", Type: domain.AccountTypeSubscription, Label: "OpenAI", Key: "ko"},
			13: {ID: 13, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, PreferredTool: "opencode", Label: "OpenCode", Key: "koc"},
		},
		connectedTools: map[int64][]string{
			10: {"claude-code"},
			11: {"claude-code"},
			12: {"codex"},
		},
	}
	svc := NewService(Stores{ToolAccountPrefs: repo, ToolAccountCacheTTL: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	// Two subscriptions of the same provider keep independent settings.
	gotA, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 10, "5m")
	if err != nil || gotA != domain.CacheWriteTTL5m || repo.lastPromptCache[10] != "5m" {
		t.Fatalf("sub A = (%q, %v), stored=%q", gotA, err, repo.lastPromptCache[10])
	}
	gotB, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 11, "1h")
	if err != nil || gotB != domain.CacheWriteTTL1h || repo.lastPromptCache[11] != "1h" || repo.lastPromptCache[10] != "5m" {
		t.Fatalf("sub B = (%q, %v), stored=%v", gotB, err, repo.lastPromptCache)
	}
	// Clearing back to tool default works.
	cleared, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 10, "")
	if err != nil || cleared != "" || repo.lastPromptCache[10] != "" {
		t.Fatalf("clear sub A = (%q, %v), stored=%q", cleared, err, repo.lastPromptCache[10])
	}
	// Provider without choices is refused.
	if _, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 12, "1h"); err == nil {
		t.Fatal("expected refusal for openai subscription")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	// Preferred tool that cannot ask is refused.
	if _, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 13, "5m"); err == nil {
		t.Fatal("expected refusal when preferred tool cannot ask")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
	}
	// Invalid duration is refused.
	if _, err := svc.SetToolAccountPromptCacheTTL(context.Background(), actor, 10, "2h"); err == nil {
		t.Fatal("expected refusal for invalid duration")
	} else {
		assertRefusalStatus(t, err, http.StatusUnprocessableEntity)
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

func TestUIServiceSuspendingTargetsOneSubscription(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	repo := &stubToolAccountUIRepo{
		accounts: map[int64]domain.ToolAccount{
			10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Label: "Claude Max", Key: "k10"},
			11: {ID: 11, OwnerUserID: 7, Provider: "anthropic", Label: "Anthropic API", Key: "k11", Suspended: true},
		},
	}
	svc := NewService(Stores{ToolAccountActions: repo, ToolAccountPrefs: repo, ToolAccountModes: repo, Tx: repo}, ports.NewFakeClock(now), "test")
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	if err := svc.SetToolAccountMode(context.Background(), actor, 10, apiv3.SubscriptionModeSuspended); err != nil {
		t.Fatalf("suspend 10: %v", err)
	}
	if err := svc.SetToolAccountMode(context.Background(), actor, 11, apiv3.SubscriptionModeAuto); err != nil {
		t.Fatalf("resume 11: %v", err)
	}
	want := []uiports.SetToolAccountSuspendedParams{
		{OwnerUserID: 7, AccountID: 10, State: "confirmed", DecidedAt: now, DecidedBy: "alice"},
		{OwnerUserID: 7, AccountID: 11, State: "excluded", DecidedAt: now, DecidedBy: "alice"},
	}
	if !slices.Equal(repo.suspendedParams, want) {
		t.Fatalf("writes = %+v", repo.suspendedParams)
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

func boolPtr(v bool) *bool { return &v }

func TestSetToolAccountKeyTermsIsTheOwnersOnKeysOnly(t *testing.T) {
	repo := &stubToolAccountUIRepo{accounts: map[int64]domain.ToolAccount{
		10: {ID: 10, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeAPI, Label: "Alice key"},
		11: {ID: 11, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, Label: "Alice plan"},
	}}
	svc := NewService(Stores{ToolAccountPrefs: repo}, ports.NewFakeClock(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)), "test")
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	terms := domain.KeyTerms{UnusedCredit: apiv3.UnusedCreditLost, AtZero: apiv3.AtZeroBills}

	if err := svc.SetToolAccountKeyTerms(context.Background(), owner, 10, terms); err != nil {
		t.Fatalf("owner on a key: %v", err)
	}
	assertRefusalStatus(t, svc.SetToolAccountKeyTerms(context.Background(), owner, 11, terms), http.StatusUnprocessableEntity)
	other := domain.Actor{Kind: domain.ActorOperator, UserID: 8}
	assertRefusalStatus(t, svc.SetToolAccountKeyTerms(context.Background(), other, 10, terms), http.StatusNotFound)
	if len(repo.keyTerms) != 1 || repo.keyTerms[0] != terms {
		t.Errorf("stored %+v, want only the owner's write", repo.keyTerms)
	}
}
