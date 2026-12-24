package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testpg"
	"odea/server/internal/testui"
)

// TestReplyToFile covers the answered file of a reply: what the send accepts,
// and what each place that reads the reply shows.
func TestReplyToFile(t *testing.T) {
	ctx := context.Background()
	pool := testpg.NewDatabase(t)
	clk := &controllableDeckClock{now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	txMgr := postgres.NewTxManager(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	bus := &testhttp.RecordingEventBus{}
	msgSvc := testmessaging.New(txMgr, msgRepo, postgres.NewAuthRepo(pool), bus, clk)
	uiSvc := testui.New(postgres.NewUIRepo(pool), clk, "test-reply-file")

	seed := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	userID := seed(`INSERT INTO users (login, display_name, email, platform_admin)
		VALUES ('reviewer', 'Reviewer', 'reviewer@example.test', true) RETURNING id`)
	machineID := seed(`INSERT INTO machines (name, kind, owner_user_id) VALUES ('worker-box', 'machine', $1) RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (name, machine_id, agent_type, repo) VALUES ('worker', $1, 'codex', 'odea') RETURNING id`, machineID)
	sessionID := seed(`INSERT INTO sessions (code, agent_id, role, adapter, wake_mode) VALUES ('wrk01', $1, 'author', 'codex', 'push') RETURNING id`, agentID)
	threadID := seed(`INSERT INTO threads (subject, scope, owner_user_id, created_by, state)
		VALUES ('Scenes', 'personal', $1, $2, 'open') RETURNING id`, userID, agentID)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, threadID, agentID, sessionID)

	message := func(content string) int64 {
		return seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content)
			VALUES ($1, $2, 'message', $3, $4, $5) RETURNING id`, threadID, userID, agentID, sessionID, content)
	}
	file := func(messageID int64, position int, name string) int64 {
		id := seed(`INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by)
			VALUES ($1, $2, 'image/png', 4, $3, $3, $4) RETURNING id`, threadID, name, fmt.Sprintf("%064d", messageID*10+int64(position)), agentID)
		exec(`INSERT INTO message_files (message_id, attachment_id, position) VALUES ($1, $2, $3)`, messageID, id, position)
		return id
	}
	parent := message("three scenes")
	first, second := file(parent, 1, "10-scene.png"), file(parent, 2, "11-scene.png")
	file(parent, 3, "12-scene.png")
	other := message("one more")
	foreign := file(other, 1, "other.png")

	operator := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "reviewer", PlatformAdmin: true}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentID, SessionID: sessionID, SessionCode: "wrk01", AgentName: "worker", MachineName: "worker-box"}

	var logBuf bytes.Buffer
	rt := &Router{
		deps: Dependencies{
			DBReady: true, UI: uiSvc, Messaging: msgSvc, EventBus: bus, Clock: clk,
			Logger: slog.New(slog.NewTextHandler(&logBuf, nil)),
		},
		mux: http.NewServeMux(),
	}
	rt.registerMessagingRoutes()
	rt.registerUIRoutes()
	t.Cleanup(func() {
		if t.Failed() && logBuf.Len() > 0 {
			t.Logf("server logs:\n%s", logBuf.String())
		}
	})
	call := func(method, path string, actor domain.Actor, body any) (int, map[string]any) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		rt.mux.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	send := func(body map[string]any) (int, map[string]any) {
		body["thread_id"], body["content"] = threadID, "this one"
		return call(http.MethodPost, "/api/v3/ui/message", operator, body)
	}
	var refusals []string
	for name, body := range map[string]map[string]any{
		"file of another message": {"reply_to": parent, "reply_to_file": foreign},
		"unknown file":            {"reply_to": parent, "reply_to_file": foreign + 1000},
		"no replied message":      {"reply_to_file": second},
	} {
		status, out := send(body)
		if status != http.StatusNotFound {
			t.Fatalf("%s: status=%d body=%v, want 404", name, status, out)
		}
		raw, _ := json.Marshal(out)
		refusals = append(refusals, string(raw))
	}
	if refusals[0] != refusals[1] || refusals[1] != refusals[2] {
		t.Fatalf("refusals differ, they tell whether the file exists: %v", refusals)
	}
	status, out := send(map[string]any{"reply_to": parent, "reply_to_file": second})
	if status != http.StatusCreated {
		t.Fatalf("send: status=%d body=%v", status, out)
	}
	replyID := int64(out["message"].(map[string]any)["id"].(float64))

	// onPage, delivered and forYou return the answered file each place shows.
	pick := func(items []any, id int64) map[string]any {
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			if got, _ := item["id"].(float64); int64(got) == id {
				f, _ := item["reply_to_file"].(map[string]any)
				return f
			}
		}
		t.Fatalf("message %d is not listed", id)
		return nil
	}
	onPage := func() map[string]any {
		_, body := call(http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", threadID), agent, nil)
		items, _ := body["items"].([]any)
		return pick(items, replyID)
	}
	delivered := func() *domain.ReplyFile {
		// Reading the page records a receipt, which would hold the reply back.
		exec(`DELETE FROM thread_receipts WHERE session_id = $1`, sessionID)
		items, err := postgres.NewOrchestrationRepo(pool).FetchUndeliveredItems(ctx,
			domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID, MachineID: machineID, OwnerUserID: userID}, replyID-1, 0, 50)
		if err != nil {
			t.Fatalf("delivery: %v", err)
		}
		for _, it := range items {
			if it.MessageID == replyID {
				return it.ReplyFile
			}
		}
		t.Fatalf("reply %d is not delivered", replyID)
		return nil
	}
	forYou := func() map[string]any {
		_, body := call(http.MethodGet, "/api/v3/ui/for-you", operator, nil)
		raw, _ := json.Marshal(body)
		var page struct {
			Threads []struct {
				Excerpts []map[string]any `json:"excerpts"`
			} `json:"threads"`
		}
		_ = json.Unmarshal(raw, &page)
		for _, th := range page.Threads {
			for _, e := range th.Excerpts {
				if f, ok := e["reply_to_file"].(map[string]any); ok {
					return f
				}
			}
		}
		return nil
	}
	expect := func(step string, rank, total int) {
		t.Helper()
		for place, f := range map[string]map[string]any{"thread page": onPage(), "for you": forYou()} {
			if rank == 0 {
				if f != nil {
					t.Errorf("%s, %s: reply_to_file = %v, want none", step, place, f)
				}
				continue
			}
			if f == nil || f["name"] != "11-scene.png" || f["rank"] != float64(rank) || f["total"] != float64(total) {
				t.Errorf("%s, %s: reply_to_file = %v, want rank %d of %d", step, place, f, rank, total)
			}
		}
		got := delivered()
		if rank == 0 && got != nil || rank != 0 && (got == nil || got.Rank != rank || got.Total != total) {
			t.Errorf("%s, delivery: %+v, want rank %d of %d", step, got, rank, total)
		}
	}

	expect("sent", 2, 3)

	exec(`UPDATE attachments SET archived_at = now() WHERE id = $1`, first)
	expect("an earlier file erased", 1, 2)
	exec(`UPDATE attachments SET archived_at = now() WHERE id = $1`, second)
	expect("answered file erased", 0, 0)
	exec(`UPDATE attachments SET archived_at = NULL`)

	exec(`UPDATE messages SET archived_at = now() WHERE id = $1`, parent)
	expect("replied message hidden", 0, 0)
	exec(`UPDATE messages SET archived_at = NULL WHERE id = $1`, parent)

	// The operator reads the whole thread; only the session entered after the replied message.
	exec(`UPDATE thread_participants SET reads_from = $1 WHERE thread_id = $2 AND agent_id = $3`, parent+1, threadID, agentID)
	if f := onPage(); f != nil {
		t.Errorf("entered later, thread page: reply_to_file = %v, want none", f)
	}
	if got := delivered(); got != nil {
		t.Errorf("entered later, delivery: %+v, want none", got)
	}

	// The session's own row rules over the agent's, as on the thread page.
	exec(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, threadID, agentID)
	if f := onPage(); f != nil {
		t.Errorf("session row over agent row, thread page: reply_to_file = %v, want none", f)
	}
	if got := delivered(); got != nil {
		t.Errorf("session row over agent row, delivery: %+v, want none", got)
	}
}
