package uiapitest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

// TestUIMessageHistoryRightsPG17 checks that GET /api/v3/ui/message-history lists only the
// threads the viewer sees: nothing of another user's thread, message or time.
func TestUIMessageHistoryRightsPG17(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()
	now := h.Clk.Now()

	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := h.Pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
		return id
	}
	other := one(`INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('hist-other', 'Other', 'hist-other@example.test', 'active', $1) RETURNING id`, now)
	machine := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'other-box', 'machine') RETURNING id`, other)
	agent := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'codex', 'other-bot', 'other-repo') RETURNING id`, machine)
	theirs := one(`INSERT INTO threads (subject, state, last_activity_at, created_by, scope, owner_user_id)
		VALUES ('Another user thread', 'open', $1, $2, 'personal', $3) RETURNING id`, now, agent, other)
	one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'private', $4) RETURNING id`, theirs, other, agent, now.Add(-time.Minute))

	mine := h.OpenThread(t, "Viewer thread", 0)
	viewerAgent := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'codex', 'viewer-bot', 'repo') RETURNING id`, h.MachineID)
	mineMessage := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'mine', $4) RETURNING id`,
		mine, h.OwnerUserID, viewerAgent, now.Add(-time.Minute))

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/message-history", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var out struct {
		Messages []struct {
			ID       int64 `json:"id"`
			ThreadID int64 `json:"thread_id"`
		} `json:"messages"`
		Threads []struct {
			ThreadID int64 `json:"thread_id"`
		} `json:"threads"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	found := false
	for _, m := range out.Messages {
		if m.ThreadID == theirs {
			t.Fatalf("message %d of another user's thread is listed", m.ID)
		}
		found = found || m.ID == mineMessage
	}
	if !found {
		t.Fatalf("the viewer's message %d is missing: %s", mineMessage, raw)
	}
	for _, th := range out.Threads {
		if th.ThreadID == theirs {
			t.Fatal("another user's thread is listed")
		}
	}

	earlier := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/message-history?until="+earlier, nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	out.Messages = nil
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode history until: %v", err)
	}
	for _, m := range out.Messages {
		if m.ID == mineMessage {
			t.Fatalf("message %d written after until is listed", m.ID)
		}
	}

	measure := func(agentID int64, code string, tokens int) {
		session := one(`INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'worker', 'claude', 'push', $3, $3) RETURNING id`, agentID, code, now)
		if _, err := h.Pool.Exec(ctx, `INSERT INTO activity_minutes (session_id, minute, prompt_tokens_per_call)
			VALUES ($1, $2, $3)`, session, now.Add(-10*time.Minute).Truncate(time.Minute), tokens); err != nil {
			t.Fatalf("seed activity: %v", err)
		}
	}
	measure(viewerAgent, "hmine", 1200)
	measure(agent, "hthem", 3400)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/message-history?with_context=true", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var withContext struct {
		Context struct {
			Sessions []struct {
				SessionCode string  `json:"session_code"`
				Tokens      []int64 `json:"tokens"`
			} `json:"sessions"`
		} `json:"context"`
	}
	if err := json.Unmarshal(raw, &withContext); err != nil {
		t.Fatalf("decode history context: %v", err)
	}
	if got := withContext.Context.Sessions; len(got) != 1 || got[0].SessionCode != "hmine" ||
		len(got[0].Tokens) != 1 || got[0].Tokens[0] != 1200 {
		t.Fatalf("context = %+v, want the viewer's session only", got)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/message-history?window_h=25", nil, h.OpHeaders)
	if resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("window_h=25: %d %s", resp.StatusCode, raw)
	}
}
