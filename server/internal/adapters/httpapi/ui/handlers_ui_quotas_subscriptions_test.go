package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubUsageSubscriptionsRepo struct {
	uiports.UIQuotasRepository
	uiports.UIDataMarksRepository
	accountsByUser map[int64][]uiports.UIQuotaAccountRow
	windowsByUser  map[int64][]uiports.UIQuotaWindowRow
	slotsByUser    map[int64][]domain.InstallationAccount
}

func (r *stubUsageSubscriptionsRepo) LoadAccountMarks(context.Context, int64) (map[int64]uiports.AccountMarks, error) {
	return nil, nil
}

func (r *stubUsageSubscriptionsRepo) ListUIQuotaAccounts(_ context.Context, userID int64) ([]uiports.UIQuotaAccountRow, error) {
	return r.accountsByUser[userID], nil
}

func (r *stubUsageSubscriptionsRepo) ListUIQuotaWindows(_ context.Context, userID int64) ([]uiports.UIQuotaWindowRow, error) {
	return r.windowsByUser[userID], nil
}

func (r *stubUsageSubscriptionsRepo) ListUIQuotaMachines(_ context.Context, userID int64) ([]uiports.UIQuotaMachineRow, error) {
	installation := domain.Installation{Accounts: r.slotsByUser[userID]}
	return []uiports.UIQuotaMachineRow{{Installations: []domain.Installation{installation}}}, nil
}

type outboundTripwireTransport struct {
	calls int
}

func (tr *outboundTripwireTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.calls++
	return nil, fmt.Errorf("unexpected outbound HTTP request: %s %s", req.Method, req.URL.String())
}

func TestComputeUsageSubscriptionsMatchesUIQuotasAndEnforcesStoredOnly(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	resets5h := now.Add(2 * time.Hour)
	resetsUnknown := now.Add(3 * time.Hour)
	expires := now.Add(15 * 24 * time.Hour)
	measuredFresh := now.Add(-2 * time.Minute)
	measuredStale := now.Add(-domain.QuotaStaleAfter - time.Minute)
	used25 := 25.0
	remUSD := 12.50

	repo := &stubUsageSubscriptionsRepo{
		accountsByUser: map[int64][]uiports.UIQuotaAccountRow{
			7: {
				{
					ID:          11,
					Provider:    "anthropic",
					Label:       "Alice Pro",
					Type:        domain.ToolAccountTypeSubscription,
					BillingTier: domain.BillingTierPaid,
					Key:         "alice@odea",
					Allowances: []domain.SubscriptionAllowance{
						{
							QuotaKey:        "extra_credit",
							Kind:            apiv3.AllowanceKindCredit,
							Payer:           apiv3.AllowancePayerPaid,
							MeasureOrigin:   apiv3.AllowanceMeasureOriginDeclared,
							RemainingAmount: &remUSD,
							Currency:        "USD",
							ExpiresAt:       &expires,
						},
					},
				},
			},
			8: {
				{
					ID:          22,
					Provider:    "openai",
					Label:       "Bob Team",
					Type:        domain.ToolAccountTypeSubscription,
					BillingTier: domain.BillingTierPaid,
					Key:         "bob@odea",
				},
			},
		},
		windowsByUser: map[int64][]uiports.UIQuotaWindowRow{
			7: {
				{
					ToolAccountID: 11,
					Scope:         "all",
					WindowName:    "5h",
					Utilization:   &used25,
					ResetsAt:      &resets5h,
					MeasuredAt:    measuredFresh,
					Source:        "connector",
					Machine:       httpx.NullableStrPtr("workstation-1"),
				},
				{
					ToolAccountID: 11,
					Scope:         "sonnet",
					WindowName:    "custom",
					Utilization:   nil,
					ResetsAt:      &resetsUnknown,
					MeasuredAt:    measuredStale,
					Source:        "connector",
				},
			},
		},
	}

	prevTransport := http.DefaultTransport
	tripwire := &outboundTripwireTransport{}
	http.DefaultTransport = tripwire
	t.Cleanup(func() { http.DefaultTransport = prevTransport })

	clk := ports.NewFakeClock(now)
	handler := NewHandler(Deps{
		Clock:   clk,
		DBReady: true,
		UI:      uiapp.NewService(uiapp.Stores{Quotas: repo, DataMarks: repo}, clk, "test"),
	})

	rec := httptest.NewRecorder()
	req := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/quotas", nil), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	handler.handleUIQuotas(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/ui/quotas = %d: %s", rec.Code, rec.Body.String())
	}
	var uiResp quotasResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &uiResp); err != nil {
		t.Fatalf("decode ui quotas: %v", err)
	}

	subResp, err := handler.ComputeUsageSubscriptions(context.Background(), 7, now)
	if err != nil {
		t.Fatalf("ComputeUsageSubscriptions error: %v", err)
	}
	if len(subResp.Subscriptions) != 1 || len(uiResp.ToolAccounts) != 1 {
		t.Fatalf("cross-owner isolation / count mismatch: sub=%d ui=%d", len(subResp.Subscriptions), len(uiResp.ToolAccounts))
	}
	sub := subResp.Subscriptions[0]
	uiAcc := uiResp.ToolAccounts[0]

	if sub.Name != uiAcc.Label || sub.Provider != uiAcc.Provider || sub.BillingTier != uiAcc.BillingTier {
		t.Fatalf("account metadata mismatch: sub=%+v ui=%+v", sub, uiAcc)
	}
	if sub.Availability.Reason != uiAcc.Availability.Reason || sub.Availability.Available != uiAcc.Availability.Available {
		t.Fatalf("availability mismatch: sub=%+v ui=%+v", sub.Availability, uiAcc.Availability)
	}
	if len(sub.Windows) != len(uiAcc.Windows) {
		t.Fatalf("windows count mismatch: sub=%d ui=%d", len(sub.Windows), len(uiAcc.Windows))
	}

	win0 := sub.Windows[0]
	if win0.ShareUsed == nil || *win0.ShareUsed != 25 || win0.ShareLeft == nil || *win0.ShareLeft != 75 {
		t.Fatalf("win0 shares = (%v, %v), want (25, 75)", win0.ShareUsed, win0.ShareLeft)
	}
	wantStart := resets5h.Add(-5 * time.Hour).UTC().Format(time.RFC3339Nano)
	if win0.StartsAt == nil || *win0.StartsAt != wantStart {
		t.Fatalf("win0.StartsAt = %v, want %s", win0.StartsAt, wantStart)
	}
	if win0.Outdated || win0.MeasuredAt != uiAcc.Windows[0].MeasuredAt || *win0.ResetsAt != *uiAcc.Windows[0].ResetsAt {
		t.Fatalf("win0 parity mismatch: sub=%+v ui=%+v", win0, uiAcc.Windows[0])
	}

	win1 := sub.Windows[1]
	if win1.ShareUsed != nil || win1.ShareLeft != nil {
		t.Fatalf("win1 unknown shares = (%v, %v), want (nil, nil)", win1.ShareUsed, win1.ShareLeft)
	}
	if win1.StartsAt != nil {
		t.Fatalf("win1.StartsAt = %v, want nil for unknown window length", *win1.StartsAt)
	}
	if !win1.Outdated {
		t.Fatal("win1.Outdated = false, want true")
	}

	if len(sub.Credits) != 1 || sub.Credits[0].QuotaKey != "extra_credit" || sub.Credits[0].ShareLeft != nil {
		t.Fatalf("credits = %+v, want 1 credit with nil ShareLeft", sub.Credits)
	}

	for idx := 0; idx < 10; idx++ {
		if _, err := handler.ComputeUsageSubscriptions(context.Background(), 7, now); err != nil {
			t.Fatalf("read %d failed: %v", idx, err)
		}
	}
	if tripwire.calls != 0 {
		t.Fatalf("outbound HTTP calls = %d, want 0", tripwire.calls)
	}
}

func TestQuotaAccountOnAnUnconfirmedToolIsUnavailable(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	repo := &stubUsageSubscriptionsRepo{accountsByUser: map[int64][]uiports.UIQuotaAccountRow{7: {{
		ID:              31,
		Provider:        "openrouter",
		Type:            domain.ToolAccountTypeSubscription,
		CapabilitiesRaw: []byte(`{"machines":{"host-b":{"tools":["opencode"],"state":"confirmed"}}}`),
		ToolChoices: map[string][]domain.InventoryChoice{
			"host-b": {{Kind: "tool", Key: "opencode", State: "detected"}},
		},
	}}}}
	clk := ports.NewFakeClock(now)
	handler := NewHandler(Deps{Clock: clk, UI: uiapp.NewService(uiapp.Stores{Quotas: repo, DataMarks: repo}, clk, "test")})

	accounts, _, err := handler.ComputeQuotaAccounts(context.Background(), 7, now, false)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("accounts = %v, err = %v", accounts, err)
	}
	got := accounts[0].Availability
	if got.Reason != domain.AvailabilityToolUnconfirmed || got.Available || !got.Excluded {
		t.Fatalf("availability = %+v", got)
	}
}
