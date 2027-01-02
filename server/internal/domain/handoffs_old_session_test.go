package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestCheckHandedOverSessionRoute(t *testing.T) {
	t.Parallel()

	handedOver := Actor{
		Kind:              ActorSession,
		SessionID:         42,
		SessionCode:       "abcde",
		SessionHandedOver: true,
	}
	active := Actor{
		Kind:              ActorSession,
		SessionID:         42,
		SessionCode:       "abcde",
		SessionHandedOver: false,
	}
	operator := Actor{Kind: ActorOperator, UserID: 1}

	refusedRoutes := []struct {
		method string
		path   string
	}{
		{"POST", "/api/v3/threads/7/join"},
		{"POST", "/api/v3/threads/7/messages"},
		{"POST", "/api/v3/requests/99/status"},
		{"GET", "/api/v3/threads"},
		{"GET", "/api/v3/me"},
		{"PATCH", "/api/v3/sessions/42"},
		{"POST", "/api/v3/sessions/42/handoff"},
		{"DELETE", "/api/v3/sessions/99"},
		{"DELETE", "/api/v3/sessions/42/extra"},
	}
	for _, route := range refusedRoutes {
		refusal := CheckHandedOverSessionRoute(handedOver, route.method, route.path)
		if refusal == nil {
			t.Fatalf("%s %s: expected refusal for handed-over session, got nil", route.method, route.path)
		}
		if refusal.Status != 409 || refusal.Code != apiv3.CodeHandoffCompleted {
			t.Fatalf("%s %s: got %d %s, want 409 %s", route.method, route.path, refusal.Status, refusal.Code, apiv3.CodeHandoffCompleted)
		}
		if !strings.Contains(strings.ToLower(refusal.Why), "you handed over, end your turn") {
			t.Fatalf("%s %s: unexpected refusal why %q", route.method, route.path, refusal.Why)
		}
		if CheckHandedOverSessionRoute(active, route.method, route.path) != nil {
			t.Fatalf("%s %s: active session must not be refused", route.method, route.path)
		}
		if CheckHandedOverSessionRoute(operator, route.method, route.path) != nil {
			t.Fatalf("%s %s: operator must not be refused", route.method, route.path)
		}
	}

	if refusal := CheckHandedOverSessionRoute(handedOver, "DELETE", "/api/v3/sessions/42"); refusal != nil {
		t.Fatalf("own DELETE /api/v3/sessions/42 must stay allowed for normal end, got %v", refusal)
	}
}

func TestHandoffPendingEndNeedsWait(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	if !HandoffPendingEndNeedsWait(false, true, false, true, base, HandoffSoftEndMax, base.Add(4*time.Minute+59*time.Second)) {
		t.Fatal("in-turn Odea session must still wait before 5 minutes")
	}
	if HandoffPendingEndNeedsWait(false, true, false, true, base, HandoffSoftEndMax, base.Add(5*time.Minute)) {
		t.Fatal("in-turn Odea session must stop waiting at 5 minutes")
	}
	if HandoffPendingEndNeedsWait(false, true, false, false, base, HandoffSoftEndMax, base.Add(time.Second)) {
		t.Fatal("idle Odea session must not wait")
	}
	if HandoffPendingEndNeedsWait(false, false, false, true, base, HandoffSoftEndMax, base.Add(time.Second)) {
		t.Fatal("external session not launched by Odea must not wait to be marked replaced")
	}
	if HandoffPendingEndNeedsWait(true, true, false, true, base, HandoffSoftEndMax, base.Add(time.Second)) {
		t.Fatal("already ended session must not wait")
	}
	if HandoffPendingEndNeedsWait(false, true, true, true, base, HandoffSoftEndMax, base.Add(time.Second)) {
		t.Fatal("immediate end must not wait")
	}
	if HandoffSoftEndShouldWaitFor(true, &base, 0, base.Add(HandoffSoftEndMax)) {
		t.Fatal("zero maxWait must default to HandoffSoftEndMax")
	}
}
