package uiapitest

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

type historyLifeJSON struct {
	SessionID     int64   `json:"session_id"`
	SuccessorID   int64   `json:"successor_session_id"`
	SessionCode   string  `json:"session_code"`
	EndedAt       *string `json:"ended_at"`
	SuccessorCode *string `json:"successor_code"`
	Succession    *string `json:"succession"`
	HibernatedAt  *string `json:"hibernated_at"`
	WokenAt       *string `json:"woken_at"`
	Efforts       []struct {
		At     string `json:"at"`
		Effort string `json:"effort"`
	} `json:"efforts"`
}

func TestUIMessageHistoryLivesPG17(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()
	now := h.Clk.Now().UTC().Truncate(time.Minute)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }

	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := h.Pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
		return id
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := h.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	mine := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'codex', 'life-bot', 'repo') RETURNING id`, h.MachineID)
	other := one(`INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('life-other', 'Other', 'life-other@example.test', 'active', $1) RETURNING id`, now)
	machine := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'life-box', 'machine') RETURNING id`, other)
	theirs := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'codex', 'their-bot', 'repo') RETURNING id`, machine)

	session := func(agent int64, code string, started time.Time, ended *time.Time) int64 {
		var reason *string
		if ended != nil {
			detached := "detached"
			reason = &detached
		}
		return one(`INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
			VALUES ($1, $2, 'worker', 'claude', 'push', $3, $3, $4, $5) RETURNING id`, agent, code, started, ended, reason)
	}
	end := ago(time.Hour)
	old := ago(30 * time.Hour)
	handed := session(mine, "lhand", ago(5*time.Hour), &end)
	next := session(mine, "lnext", ago(time.Hour), nil)
	slept := session(mine, "lslep", ago(4*time.Hour), &end)
	foreignNext := session(mine, "lfore", ago(3*time.Hour), &end)
	stranger := session(theirs, "lthem", ago(time.Hour), nil)
	session(mine, "lgone", ago(40*time.Hour), &old)

	handoff := func(from, agent int64, state, trigger string, successor *int64, deposited, done *time.Time) {
		exec(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, trigger_kind,
			successor_session_id, deposited_at, done_at, handoff_note)
			VALUES ($1, $2, $3, 'agent', 'life-bot', $4, $5, $6, $7, 'note')`, from, agent, state, trigger, successor, deposited, done)
	}
	deposited := ago(2 * time.Hour)
	handoff(handed, mine, "done", "auto", &next, &deposited, &end)
	handoff(slept, mine, "hibernated", "hibernate", nil, &deposited, nil)
	handoff(foreignNext, mine, "done", "manual", &stranger, &deposited, &end)
	exec(`UPDATE sessions SET relaunch_of = $1 WHERE id = $2`, foreignNext, stranger)

	for _, m := range []struct {
		before time.Duration
		effort string
	}{{26 * time.Hour, "low"}, {25 * time.Hour, "medium"}, {3 * time.Hour, "medium"}, {2 * time.Hour, "high"}, {90 * time.Minute, "high"}} {
		exec(`INSERT INTO activity_minutes (session_id, minute, reasoning) VALUES ($1, $2, $3)`, handed, ago(m.before), m.effort)
	}

	thread := h.OpenThread(t, "Lives thread", 0)
	message := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'hello', $4) RETURNING id`, thread, h.OwnerUserID, mine, ago(30*time.Minute))
	late := session(mine, "llate", ago(2*time.Hour), nil)
	for _, r := range []struct {
		session int64
		joined  time.Time
	}{{next, ago(45 * time.Minute)}, {late, ago(10 * time.Minute)}} {
		exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
			thread, mine, r.session, r.joined)
		exec(`INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, $3, 'push')`,
			r.session, thread, message)
	}

	get := func(query string) (map[string]historyLifeJSON, map[int64][]string, string) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/message-history"+query, nil, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, http.StatusOK)
		var out struct {
			Messages []struct {
				ID               int64    `json:"id"`
				ReaderCodes      []string `json:"reader_codes"`
				ReaderSessionIDs []int64  `json:"reader_session_ids"`
			} `json:"messages"`
			Lives *struct {
				Sessions []historyLifeJSON `json:"sessions"`
			} `json:"lives"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode history: %v", err)
		}
		readers := map[int64][]string{}
		for _, m := range out.Messages {
			readers[m.ID] = m.ReaderCodes
			if len(m.ReaderSessionIDs) != len(m.ReaderCodes) {
				t.Fatalf("reader numbers = %v, codes = %v", m.ReaderSessionIDs, m.ReaderCodes)
			}
		}
		if out.Lives == nil {
			return nil, readers, string(raw)
		}
		lives := map[string]historyLifeJSON{}
		for _, s := range out.Lives.Sessions {
			lives[s.SessionCode] = s
		}
		return lives, readers, string(raw)
	}

	lives, readers, _ := get("")
	if lives != nil {
		t.Fatalf("lives = %+v without with_lives, want null", lives)
	}
	if want := []string{"lnext"}; !reflect.DeepEqual(readers[message], want) {
		t.Fatalf("reader_codes = %v, want %v: llate joined after the message", readers[message], want)
	}

	lives, _, raw := get("?with_lives=true")
	if strings.Contains(raw, "lthem") {
		t.Fatalf("another user's session appears: %s", raw)
	}
	if _, ok := lives["lgone"]; ok {
		t.Fatal("a session ended before the period is listed")
	}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	if l := lives["lhand"]; text(l.SuccessorCode) != "lnext" || text(l.Succession) != "handoff" || l.SuccessorID == 0 || l.SuccessorID != lives["lnext"].SessionID {
		t.Fatalf("handed off = %+v", l)
	}
	var efforts []string
	for _, e := range lives["lhand"].Efforts {
		efforts = append(efforts, e.Effort)
	}
	if want := []string{"medium", "high"}; !reflect.DeepEqual(efforts, want) {
		t.Fatalf("efforts = %v, want %v", efforts, want)
	}
	if l := lives["lslep"]; l.HibernatedAt == nil || l.WokenAt != nil || l.Succession != nil {
		t.Fatalf("hibernating = %+v", l)
	}
	if l := lives["lfore"]; l.SuccessorCode != nil || l.Succession != nil {
		t.Fatalf("foreign successor = %+v", l)
	}
	if l := lives["lnext"]; l.EndedAt != nil || l.Succession != nil {
		t.Fatalf("live = %+v", l)
	}

	lives, _, _ = get("?with_lives=true&window_h=1&until=" + ago(6*time.Hour).Format(time.RFC3339))
	if _, ok := lives["lhand"]; ok {
		t.Fatal("a session started after the period is listed")
	}
}
