package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func testDelegationBaseInput(now time.Time) DelegatedToolAcceptanceInput {
	return DelegatedToolAcceptanceInput{
		Actor: Actor{
			Kind:        ActorSession,
			UserID:      10,
			UserLogin:   "alice",
			MachineID:   1,
			MachineName: "laptop",
			SessionID:   100,
			SessionCode: "ab12c",
			AgentID:     50,
			AgentName:   "worker",
			AgentType:   "tool-a",
		},
		MachineID:          2,
		MachineName:        "box",
		MachineOwnerUserID: 10,
		Tool:               "tool-b",
		ToolInstalled:      true,
		ToolState:          "detected",
		Accounts: []DelegatedToolAccount{
			{ID: 1, Provider: "prov-free", Label: "Free Plan", Type: AccountTypeSubscription, BillingTier: BillingTierFree},
		},
		Delegations: []DecisionDelegation{
			{
				ID:          7,
				OwnerUserID: 10,
				AgentID:     50,
				Kind:        DecisionDelegationAcceptFreeTool,
				MachineIDs:  []int64{2},
				GrantedAt:   now.Add(-time.Hour),
				ExpiresAt:   now.Add(24 * time.Hour),
			},
		},
		Now: now,
	}
}

func TestValidateDecisionDelegationOwnerRefusals(t *testing.T) {
	t.Parallel()

	if ref := ValidateDecisionDelegationOwner(Actor{}); ref == nil || ref.Status != 401 || ref.Code != apiv3.CodeMissingToken {
		t.Fatalf("anonymous = %+v, want 401 missing_token", ref)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
	}{
		{"session", Actor{Kind: ActorSession, UserID: 10, SessionID: 100, AgentID: 50}},
		{"machine", Actor{Kind: ActorMachine, UserID: 10, MachineID: 1}},
		{"gateway", Actor{Kind: ActorGateway, UserID: 10, GatewayID: 3}},
		{"guest_session", Actor{Kind: ActorSession, UserID: 10, SessionID: 101, AgentType: "guest", GatewayID: 4}},
		{"operator_without_user", Actor{Kind: ActorOperator, UserID: 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ref := ValidateDecisionDelegationOwner(tc.actor)
			if ref == nil || ref.Status != 403 || ref.Code != apiv3.CodeNotOperator {
				t.Fatalf("%s = %+v, want 403 not_operator", tc.name, ref)
			}
		})
	}
	if ref := ValidateDecisionDelegationOwner(Actor{Kind: ActorOperator, UserID: 10, UserLogin: "alice"}); ref != nil {
		t.Fatalf("signed-in owner unexpectedly refused: %+v", ref)
	}
}

func TestValidateDecisionDelegationGrant(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)

	kind, machines, ref := ValidateDecisionDelegationGrant("accept_free_tool", []int64{3, 1, 3}, now.Add(DecisionDelegationMaxDuration), now)
	if ref != nil || kind != DecisionDelegationAcceptFreeTool || len(machines) != 2 || machines[0] != 1 || machines[1] != 3 {
		t.Fatalf("valid max duration grant = (%q, %v, %+v)", kind, machines, ref)
	}

	for _, tc := range []struct {
		name       string
		kind       string
		machineIDs []int64
		expiresAt  time.Time
		wantField  string
	}{
		{"unknown kind", "accept_paid_tool", []int64{1}, now.Add(time.Hour), "kind"},
		{"empty kind", "", []int64{1}, now.Add(time.Hour), "kind"},
		{"no machines", "accept_free_tool", nil, now.Add(time.Hour), "machine_ids"},
		{"non-positive machine", "accept_free_tool", []int64{1, 0}, now.Add(time.Hour), "machine_ids"},
		{"missing expiry", "accept_free_tool", []int64{1}, time.Time{}, "expires_at"},
		{"past expiry", "accept_free_tool", []int64{1}, now.Add(-time.Minute), "expires_at"},
		{"equal expiry", "accept_free_tool", []int64{1}, now, "expires_at"},
		{"over 30 days", "accept_free_tool", []int64{1}, now.Add(DecisionDelegationMaxDuration + time.Second), "expires_at"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, got := ValidateDecisionDelegationGrant(tc.kind, tc.machineIDs, tc.expiresAt, now)
			if got == nil || got.Status != 422 || got.Code != apiv3.CodeInvalidField {
				t.Fatalf("%s = %+v, want 422 invalid_field", tc.name, got)
			}
			if len(got.Fields) == 0 || got.Fields[0].Name != tc.wantField {
				t.Fatalf("%s fields = %+v, want field %q", tc.name, got.Fields, tc.wantField)
			}
		})
	}
}

func TestCheckDelegatedFreeToolAcceptanceAllowedCases(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)

	t.Run("free account accepted", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		delegation, ref := CheckDelegatedFreeToolAcceptance(input)
		if ref != nil || delegation.ID != 7 {
			t.Fatalf("got (%+v, %+v), want delegation 7", delegation, ref)
		}
	})

	t.Run("local account accepted even with blank billing tier", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		input.Accounts = []DelegatedToolAccount{
			{ID: 2, Provider: LocalAccountProvider, Label: "Local Model", Type: AccountTypeLocal, BillingTier: ""},
		}
		if _, ref := CheckDelegatedFreeToolAcceptance(input); ref != nil {
			t.Fatalf("local account refused: %+v", ref)
		}
	})

	t.Run("mixed free and local accounts accepted", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		input.Accounts = []DelegatedToolAccount{
			{ID: 1, Provider: "prov-a", Label: "Free", Type: AccountTypeSubscription, BillingTier: BillingTierFree},
			{ID: 2, Provider: LocalAccountProvider, Label: "Local", Type: AccountTypeLocal, BillingTier: BillingTierLocal},
		}
		if _, ref := CheckDelegatedFreeToolAcceptance(input); ref != nil {
			t.Fatalf("mixed free+local refused: %+v", ref)
		}
	})

	t.Run("owner override paid to free accepted", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		input.Accounts = []DelegatedToolAccount{
			{ID: 1, Provider: "prov-a", Label: "Promo", Type: AccountTypeSubscription, BillingTier: BillingTierPaid, BillingTierOverride: BillingTierFree},
		}
		if _, ref := CheckDelegatedFreeToolAcceptance(input); ref != nil {
			t.Fatalf("override to free refused: %+v", ref)
		}
	})

	t.Run("free allowances accepted", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		input.Accounts = []DelegatedToolAccount{
			{
				ID: 1, Provider: "prov-a", Label: "Allowance Free", Type: AccountTypeSubscription, BillingTier: BillingTierPaid,
				Allowances: []SubscriptionAllowance{{Payer: AllowancePayerFree}},
			},
		}
		if _, ref := CheckDelegatedFreeToolAcceptance(input); ref != nil {
			t.Fatalf("free allowances refused: %+v", ref)
		}
	})

	t.Run("active delegation wins alongside expired and withdrawn ones", func(t *testing.T) {
		t.Parallel()
		input := testDelegationBaseInput(now)
		withdrawnAt := now.Add(-10 * time.Minute)
		input.Delegations = []DecisionDelegation{
			{ID: 1, OwnerUserID: 10, AgentID: 50, Kind: DecisionDelegationAcceptFreeTool, MachineIDs: []int64{2}, ExpiresAt: now.Add(-time.Minute)},
			{ID: 2, OwnerUserID: 10, AgentID: 50, Kind: DecisionDelegationAcceptFreeTool, MachineIDs: []int64{2}, ExpiresAt: now.Add(time.Hour), WithdrawnAt: &withdrawnAt},
			{ID: 9, OwnerUserID: 10, AgentID: 50, Kind: DecisionDelegationAcceptFreeTool, MachineIDs: []int64{2}, ExpiresAt: now.Add(2 * time.Hour)},
		}
		delegation, ref := CheckDelegatedFreeToolAcceptance(input)
		if ref != nil || delegation.ID != 9 {
			t.Fatalf("got (%+v, %+v), want delegation 9", delegation, ref)
		}
	})
}

func TestCheckDelegatedFreeToolAcceptanceRefusals(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	withdrawnAt := now.Add(-time.Minute)

	cases := []struct {
		name       string
		mutate     func(*DelegatedToolAcceptanceInput)
		wantStatus int
		wantCode   apiv3.RefusalCode
	}{
		{
			name:       "unauthenticated caller",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Actor = Actor{} },
			wantStatus: 401,
			wantCode:   apiv3.CodeAccessDenied,
		},
		{
			name:       "gateway caller",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Actor.Kind = ActorGateway; in.Actor.GatewayID = 5 },
			wantStatus: 403,
			wantCode:   apiv3.CodeAccessDenied,
		},
		{
			name:       "operator caller",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Actor.Kind = ActorOperator },
			wantStatus: 403,
			wantCode:   apiv3.CodeAccessDenied,
		},
		{
			name:       "liaison session",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.IsLiaison = true },
			wantStatus: 403,
			wantCode:   apiv3.CodeAccessDenied,
		},
		{
			name:       "human agent session",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Actor.AgentType = AgentTypeHuman },
			wantStatus: 403,
			wantCode:   apiv3.CodeAccessDenied,
		},
		{
			name:       "another owners machine",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.MachineOwnerUserID = 99 },
			wantStatus: 404,
			wantCode:   apiv3.CodeNoMachine,
		},
		{
			name:       "retired machine",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.MachineRetired = true },
			wantStatus: 409,
			wantCode:   apiv3.CodeMachineRetired,
		},
		{
			name:       "no delegation",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations = nil },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationRequired,
		},
		{
			name:       "delegation belongs to another agent",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations[0].AgentID = 51 },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationRequired,
		},
		{
			name:       "delegation covers another machine",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations[0].MachineIDs = []int64{999} },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationRequired,
		},
		{
			name:       "expired delegation strictly in past",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations[0].ExpiresAt = now.Add(-time.Second) },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationExpired,
		},
		{
			name:       "expired delegation at exact boundary",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations[0].ExpiresAt = now },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationExpired,
		},
		{
			name:       "withdrawn delegation",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Delegations[0].WithdrawnAt = &withdrawnAt },
			wantStatus: 403,
			wantCode:   apiv3.CodeDelegationWithdrawn,
		},
		{
			name:       "tool excluded by owner",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.ToolState = "excluded" },
			wantStatus: 409,
			wantCode:   apiv3.CodeToolExcluded,
		},
		{
			name:       "tool removed by owner",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.ToolState = "removed" },
			wantStatus: 409,
			wantCode:   apiv3.CodeToolRemoved,
		},
		{
			name:       "tool already confirmed",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.ToolState = "confirmed" },
			wantStatus: 409,
			wantCode:   apiv3.CodeAlreadyDecided,
		},
		{
			name:       "tool absent or not installed",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.ToolInstalled = false; in.ToolState = "absent" },
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotDetected,
		},
		{
			name:       "no declared account",
			mutate:     func(in *DelegatedToolAcceptanceInput) { in.Accounts = nil },
			wantStatus: 409,
			wantCode:   apiv3.CodeToolAccountRequired,
		},
		{
			name: "paid account",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-paid", Label: "Pro", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "unknown billing tier counts as paid",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-x", Label: "Mystery", Type: AccountTypeSubscription, BillingTier: BillingTier("enterprise")},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "empty billing tier on non-local account counts as paid",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-x", Label: "Unset", Type: AccountTypeAPI, BillingTier: ""},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "free and paid accounts mixed",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-a", Label: "Free", Type: AccountTypeSubscription, BillingTier: BillingTierFree},
					{ID: 2, Provider: "prov-b", Label: "Paid", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "free account overridden to paid",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-a", Label: "Overridden", Type: AccountTypeSubscription, BillingTier: BillingTierFree, BillingTierOverride: BillingTierPaid},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "free account with unknown override counts as paid",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{ID: 1, Provider: "prov-a", Label: "BadOverride", Type: AccountTypeSubscription, BillingTier: BillingTierFree, BillingTierOverride: BillingTier("mystery")},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
		{
			name: "account with paid allowance refused",
			mutate: func(input *DelegatedToolAcceptanceInput) {
				input.Accounts = []DelegatedToolAccount{
					{
						ID: 1, Provider: "prov-a", Label: "MixedAllowance", Type: AccountTypeSubscription, BillingTier: BillingTierFree,
						Allowances: []SubscriptionAllowance{
							{Payer: AllowancePayerFree},
							{Payer: AllowancePayerPaid},
						},
					},
				}
			},
			wantStatus: 409,
			wantCode:   apiv3.CodeToolNotFree,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := testDelegationBaseInput(now)
			tc.mutate(&input)
			_, ref := CheckDelegatedFreeToolAcceptance(input)
			if ref == nil {
				t.Fatalf("%s: expected refusal %d/%s, got nil", tc.name, tc.wantStatus, tc.wantCode)
			}
			if ref.Status != tc.wantStatus || ref.Code != tc.wantCode {
				t.Fatalf("%s: got %d/%s (%s), want %d/%s", tc.name, ref.Status, ref.Code, ref.Why, tc.wantStatus, tc.wantCode)
			}
			if strings.TrimSpace(ref.Why) == "" || strings.TrimSpace(ref.WhatToDo) == "" {
				t.Fatalf("%s: refusal missing why or what_to_do: %+v", tc.name, ref)
			}
		})
	}
}

func TestFormatDelegatedDeciderNeverUsesOwnerNameAndFitsColumn(t *testing.T) {
	t.Parallel()

	actor := Actor{
		Kind:        ActorSession,
		UserLogin:   "alice",
		AgentName:   "worker",
		MachineName: "laptop",
		SessionCode: "ab12c",
	}
	got := FormatDelegatedDecider(actor)
	if got != "worker@laptop#ab12c" {
		t.Fatalf("FormatDelegatedDecider() = %q, want worker@laptop#ab12c", got)
	}
	if strings.Contains(got, "alice") {
		t.Fatalf("FormatDelegatedDecider() leaked owner name: %q", got)
	}

	longActor := Actor{
		Kind:        ActorSession,
		UserLogin:   "alice",
		AgentName:   strings.Repeat("a", 60),
		MachineName: strings.Repeat("b", 60),
		SessionCode: "xy99z",
	}
	longGot := FormatDelegatedDecider(longActor)
	if len([]rune(longGot)) > maxDecidedByRunes {
		t.Fatalf("length = %d > %d: %q", len([]rune(longGot)), maxDecidedByRunes, longGot)
	}
	if !strings.HasSuffix(longGot, "#xy99z") {
		t.Fatalf("session code suffix lost: %q", longGot)
	}
}
