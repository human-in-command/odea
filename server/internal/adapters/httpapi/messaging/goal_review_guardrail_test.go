package messaging_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
)

func checkGoalReviewRefusal(t *testing.T, client *testhttp.TestClient, pool *pgxpool.Pool, clk *ports.FakeClock, opHeaders, machHeaders map[string]string) {
	t.Helper()
	ctx := context.Background()
	openSession := func(name string) (map[string]string, string) {
		session := client.MustJSON(http.MethodPost, "/api/v3/sessions", machHeaders, map[string]any{
			"name": name, "agent_type": "claude-code", "repo": "demo",
		}, http.StatusOK)
		code := session["code"].(string)
		return map[string]string{"X-Odea-Token": machHeaders["X-Odea-Token"], "X-Odea-Session": code},
			name + "@workstation#" + code
	}
	pilot, _ := openSession("goal-pilot")
	other, otherAddress := openSession("goal-worker")

	thread := client.MustJSON(http.MethodPost, "/api/v3/threads", pilot, map[string]any{
		"subject": "Ignored goal reminders", "goal": "Ship the importer",
		"participants": []string{otherAddress, "owner@odea"},
	}, http.StatusCreated)
	threadID := int64(thread["id"].(float64))
	base := fmt.Sprintf("/api/v3/threads/%d", threadID)

	read := func(headers map[string]string) {
		t.Helper()
		cursor := "0"
		for {
			page := client.MustJSON(http.MethodGet, base+"/messages?limit=100&after="+cursor, headers, nil, http.StatusOK)
			if page["has_more"] != true {
				return
			}
			next, _ := page["next_cursor"].(string)
			if next == "" {
				t.Fatalf("paged read has more messages but no next cursor: %v", page)
			}
			cursor = next
		}
	}
	post := func(headers map[string]string, body map[string]any) map[string]any {
		return client.MustJSON(http.MethodPost, base+"/messages", headers, body, http.StatusCreated)
	}
	refused := func(route string, body map[string]any) {
		t.Helper()
		status, got := client.DoJSON(http.MethodPost, base+route, pilot, body)
		if status != http.StatusConflict || got["error"] != "goal_review_required" {
			t.Fatalf("%s status=%d body=%v, want 409 goal_review_required", route, status, got)
		}
	}
	ignoreReminders := func() {
		t.Helper()
		clk.Advance(time.Duration(domain.DefaultGoalStaleDays+1) * 24 * time.Hour)
		if _, err := pool.Exec(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			SELECT t.id, t.owner_user_id, 'message', s.agent_id, s.id, 'Exchange', $3::timestamptz + n * interval '1 second'
			FROM threads t, sessions s, generate_series(1, $4::int) n
			WHERE t.id = $1 AND s.code = $2
		`, threadID, other["X-Odea-Session"], clk.Now().Add(-time.Hour), domain.DefaultGoalStaleMessages); err != nil {
			t.Fatalf("seed messages: %v", err)
		}
		events := postgres.NewConductRepo(pool)
		for range domain.DefaultGoalReviewRefuseAt {
			if err := events.RecordConductEvent(ctx, domain.ConductEventRecord{
				At: clk.Now(), Rule: domain.ConductRuleGoalStale, Outcome: domain.ConductOutcomeReminded, ThreadID: &threadID,
			}); err != nil {
				t.Fatalf("seed reminder: %v", err)
			}
		}
		clk.Advance(time.Minute)
	}
	count := func(query string) int {
		t.Helper()
		var total int
		if err := pool.QueryRow(ctx, query, threadID).Scan(&total); err != nil {
			t.Fatalf("count: %v", err)
		}
		return total
	}
	const messagesQuery = `SELECT COUNT(*) FROM messages WHERE thread_id = $1`

	ignoreReminders()
	read(pilot)
	before := count(messagesQuery)
	message := map[string]any{"content": "Carrying on."}
	refused("/messages", message)
	if after := count(messagesQuery); after != before {
		t.Fatalf("a refused message was stored: %d -> %d", before, after)
	}
	if blocked := count(`SELECT COUNT(*) FROM conduct_events WHERE thread_id = $1 AND rule = 'goal_review_required' AND outcome = 'blocked'`); blocked != 1 {
		t.Fatalf("blocked events = %d, want 1", blocked)
	}

	read(other)
	post(other, map[string]any{"content": "Another agent writes freely."})
	human := post(opHeaders, map[string]any{"content": "A human writes freely."})
	read(pilot)
	post(pilot, map[string]any{"content": "Answering you.", "reply_to": human["id"]})
	refused("/messages", map[string]any{"content": "A second message, nobody spoke in between."})
	human = post(opHeaders, map[string]any{"content": "One more thing."})
	read(pilot)
	post(pilot, map[string]any{"content": "Right after the human."})
	refused("/messages", message)
	refused("/messages", map[string]any{"content": "New work.", "reply_to": human["id"], "request": map[string]any{"recipients": []string{otherAddress}}})
	refused("/requests", map[string]any{"content": "New work.", "recipients": []string{otherAddress}})

	read(other)
	post(other, map[string]any{"content": "Done on my side."})
	read(pilot)
	refused("/messages", message)
	client.MustJSON(http.MethodPost, base+"/goal/confirm", pilot, map[string]any{}, http.StatusOK)
	read(pilot)
	post(pilot, message)

	ignoreReminders()
	read(pilot)
	refused("/messages", message)
	client.MustJSON(http.MethodPut, base+"/goal", pilot, map[string]any{"goal": "Ship the exporter"}, http.StatusOK)
	read(pilot)
	post(pilot, message)

	ignoreReminders()
	read(pilot)
	refused("/messages", message)
	client.MustJSON(http.MethodPost, base+"/close", pilot, map[string]any{"conclusion": "Importer shipped."}, http.StatusOK)
}
