package session_test

import (
	"testing"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
)

// The tests in this file prove that the typed session view helpers and
// responses write the exact same JSON bytes as the maps they replaced.
// Free JSON by nature: contenthttp.GuestAccessResponse.ExpiresOn (forwarded from the
// gateway event payload's expire_le / deadline field).

func TestSessionAnswerJSONWire(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	testhttp.AssertSameWire(t, "will answer", nil, httpx.SessionAnswerJSON(domain.SessionAnswer{State: "listening"}))
	testhttp.AssertSameWire(t, "suspended",
		map[string]any{"reason": "subscription_suspended", "until": nil},
		httpx.SessionAnswerJSON(domain.SessionAnswer{State: domain.SessionStateWillNotAnswer, Reason: domain.AnswerReasonSubscriptionSuspended}),
	)
	testhttp.AssertSameWire(t, "paused until",
		map[string]any{"reason": "subscription_paused", "until": ts.UTC().Format(time.RFC3339Nano)},
		httpx.SessionAnswerJSON(domain.SessionAnswer{State: domain.SessionStateWillNotAnswer, Reason: domain.AnswerReasonSubscriptionPaused, Until: &ts}),
	)
}

func TestSessionActivityViewWire(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	since := now.Add(-30 * time.Second)
	actAt := now.Add(-10 * time.Second)
	caps := []byte(`{"present":{"odea/session.activity.read":{"reliability":"observed"}}}`)

	actNil, busyNil := httpx.BuildSessionActivityView(now, nil, nil, caps)
	testhttp.AssertSameWire(t, "nil presence", nil, actNil)
	if busyNil {
		t.Fatal("expected not busy for nil presence")
	}

	pres := &ports.SessionPresence{
		ActivityState:  "working",
		ActivityDetail: "edit <file> & test",
		ActivitySince:  &since,
		ActivityAt:     &actAt,
		LastSeenAt:     actAt,
	}
	act, busy := httpx.BuildSessionActivityView(now, nil, pres, caps)
	if !busy {
		t.Fatal("expected busy for working presence")
	}
	former := map[string]any{
		"state":       "working",
		"detail":      "edit <file> & test",
		"since":       since.UTC().Format(time.RFC3339Nano),
		"age_s":       10,
		"stale":       false,
		"reliability": "observed",
	}
	testhttp.AssertSameWire(t, "active presence", former, act)

	staleAt := now.Add(-20 * time.Minute)
	presStale := &ports.SessionPresence{
		ActivityState:  "working",
		ActivityDetail: "ignored",
		ActivityAt:     &staleAt,
		LastSeenAt:     staleAt,
	}
	actStale, _ := httpx.BuildSessionActivityView(now, nil, presStale, nil)
	formerStale := map[string]any{
		"state":       "unknown",
		"detail":      nil,
		"since":       nil,
		"age_s":       1200,
		"stale":       true,
		"reliability": nil,
	}
	testhttp.AssertSameWire(t, "stale presence", formerStale, actStale)
}

func TestBuildLaunchOfferAccountsWire(t *testing.T) {
	t.Parallel()
	if got := uihttp.BuildLaunchOfferAccounts(domain.Installation{}); got != nil {
		t.Fatalf("empty accounts = %v, want nil", got)
	}
	inst := domain.Installation{
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: 10, Provider: "anthropic", Label: "work <A> & B", IsDefault: true, Models: []byte(`[{"id":"claude-4"}]`)},
			{ToolAccountID: 11, Provider: "openai", Label: "personal", IsDefault: false, Models: nil},
		},
	}
	former := []map[string]any{
		{"tool_account_id": int64(10), "provider": "anthropic", "label": "work <A> & B", "is_default": true, "models": []string{"claude-4"}},
		{"tool_account_id": int64(11), "provider": "openai", "label": "personal", "is_default": false, "models": []string{}},
	}
	testhttp.AssertSameWire(t, "launch offer accounts", former, uihttp.BuildLaunchOfferAccounts(inst))
}

func TestGuestGatewayAccessWire(t *testing.T) {
	t.Parallel()
	if got := contenthttp.GuestGatewayAccess("invited", nil); got != nil {
		t.Fatalf("nil = %+v", got)
	}
	if got := contenthttp.GuestGatewayAccess("invited", []byte(`{"par":"humain","qui":"Alice","invite":"Bob"}`)); got != nil {
		t.Fatalf("non-gateway = %+v", got)
	}
	// A row stored with the French keys, with the typed keys, and the oldest
	// English keys all read the same access.
	cases := []struct {
		name, event, raw string
		want             map[string]any
	}{
		{"legacy", "invited", `{"par":"passerelle","etape":"entree","par_qui":"Alice <org>","qui":"Guest","expire_le":"2026-12-25"}`,
			map[string]any{"by": "Alice <org>", "expires_on": "2026-12-25", "in": nil, "step": "entry", "up_to": nil}},
		{"typed", "invited", `{"cause":"gateway","invitee":"Guest","actor":{"name":"Alice <org>"},"gateway":{"step":"code","deadline":"2026-12-25"}}`,
			map[string]any{"by": "Alice <org>", "expires_on": "2026-12-25", "in": nil, "step": "code", "up_to": nil}},
		{"joined", "joined", `{"cause":"gateway","participant":"Guest","gateway":{"step":"entry"}}`,
			map[string]any{"by": "", "expires_on": nil, "in": nil, "step": "entry", "up_to": nil}},
		{"removed", "removed", `{"cause":"gateway","removed":"Guest","actor":{"name":"Bob & Co"},"gateway":{"step":"revoked","deadline":"2026-12-31 <midnight>"}}`,
			map[string]any{"by": "Bob & Co", "expires_on": "2026-12-31 <midnight>", "in": nil, "step": "revoked", "up_to": nil}},
	}
	for _, tc := range cases {
		testhttp.AssertSameWire(t, tc.name, tc.want, contenthttp.GuestGatewayAccess(tc.event, []byte(tc.raw)))
	}
}

func TestStructuralSessionLiveState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 14, 0, 0, 0, time.UTC)
	conn := "connector"
	fresh := now.Add(-10 * time.Second)
	inTurn := true

	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{Hibernated: true}); got != "hibernated" {
		t.Fatalf("hibernated = %q", got)
	}
	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{Hibernated: true, HasDisconnection: true}); got != "unreachable" {
		t.Fatalf("hibernated+disconnected = %q", got)
	}
	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{EndedAt: &fresh}); got != "ended" {
		t.Fatalf("ended = %q", got)
	}
	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{Presence: &ports.SessionPresence{InTurn: &inTurn}}); got != "busy" {
		t.Fatalf("busy = %q", got)
	}
	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{Deliverer: &conn, HeartbeatAt: &fresh}); got != "listening" {
		t.Fatalf("listening = %q", got)
	}
	if got := httpx.StructuralSessionLiveState(now, httpx.SessionLiveStateInput{InactiveAfterMin: 5}); got != "inactive" {
		t.Fatalf("inactive = %q", got)
	}
}
