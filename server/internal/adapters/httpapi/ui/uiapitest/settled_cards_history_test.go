package uiapitest

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestSettledSecretsAndSessionEndsAreReadInHistoryPG17(t *testing.T) {
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := harness.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	insert := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := harness.Pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("insert %q: %v", q, err)
		}
		return id
	}

	askerSID, askerCode, askerAgent := harness.DeclareSession(t, "asker")
	takerSID, _, _ := harness.DeclareSession(t, "taker")
	targetSID, targetCode, _ := harness.DeclareSession(t, "target")
	thread := harness.OpenThread(t, "Release", 0, "asker@workstation#"+askerCode)

	secret := func() int64 {
		t.Helper()
		return insert(`INSERT INTO secrets (thread_id, entrusted_by, expires_at, recipient_count)
			VALUES ($1, $2, now() + interval '1 hour', 1) RETURNING id`, thread, askerAgent)
	}
	given := secret()
	exec(`INSERT INTO secret_share_approvals (secret_id, owner_user_id, sender_session_id, recipient_session_id, state, closed_at, answered_by)
		VALUES ($1, $2, $3, $4, 'approved', now(), $2)`, given, harness.OwnerUserID, askerSID, takerSID)
	refused := secret()
	exec(`INSERT INTO secret_share_approvals (secret_id, owner_user_id, sender_session_id, recipient_session_id, state, closed_at, answered_by)
		VALUES ($1, $2, $3, $4, 'refused', now(), $2)`, refused, harness.OwnerUserID, askerSID, takerSID)
	pending := secret()
	exec(`INSERT INTO secret_share_approvals (secret_id, owner_user_id, sender_session_id, recipient_session_id, state)
		VALUES ($1, $2, $3, $4, 'pending')`, pending, harness.OwnerUserID, askerSID, takerSID)
	ended := insert(`INSERT INTO session_termination_requests (owner_user_id, target_session_id, requester_session_id, reason, state, closed_at, answered_by)
		VALUES ($1, $2, $3, 'The work is done.', 'approved', now(), $1) RETURNING id`, harness.OwnerUserID, targetSID, askerSID)

	resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/ui/for-you/history", nil, harness.OpHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history status=%d body=%s", resp.StatusCode, raw)
	}
	var history struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(raw, &history); err != nil {
		t.Fatal(err)
	}
	entries := slices.DeleteFunc(history.Entries, func(entry map[string]any) bool {
		return entry["kind"] != "secret_approval" && entry["kind"] != "session_end"
	})
	find := func(kind string, id int64) map[string]any {
		t.Helper()
		for _, entry := range entries {
			if entry["kind"] == kind && entry["id"] == float64(id) {
				return entry
			}
		}
		t.Fatalf("no %s row %d in history: %v", kind, id, entries)
		return nil
	}

	if len(entries) != 3 {
		t.Fatalf("want the three settled rows only, got %d: %v", len(entries), entries)
	}
	if e := find("secret_approval", given); e["outcome"] != "approved" || e["sub_state"] != "approved" ||
		e["thread_subject"] != "Release" || e["thread_id"] != float64(thread) {
		t.Errorf("the given secret: %v", e)
	}
	if e := find("secret_approval", refused); e["outcome"] != "denied" || e["sub_state"] != "refused" ||
		e["thread_subject"] != "Release" {
		t.Errorf("the refused secret: %v", e)
	}
	if e := find("session_end", ended); e["outcome"] != "approved" || e["sub_state"] != "approved" ||
		e["title"] != targetCode || e["detail"] != "The work is done." || e["session_id"] != float64(targetSID) {
		t.Errorf("the decided session end: %v", e)
	}
	for _, entry := range entries {
		if entry["kind"] == "secret_approval" && entry["id"] == float64(pending) {
			t.Errorf("a pending secret is in history: %v", entry)
		}
	}
}
