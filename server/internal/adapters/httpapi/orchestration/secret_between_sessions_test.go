package orchestration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

const sharedSecretValue = "s3cr3t-between-sessions-0001"

type sharedSecretScene struct {
	h                               *testserver.W3Harness
	tid                             int64
	giverSID, takerSID, otherSID    int64
	giverCode, takerCode, otherCode string
	takerAgent                      int64
}

func newSharedSecretScene(t *testing.T) sharedSecretScene {
	t.Helper()
	s := sharedSecretScene{h: testserver.SetupW3Harness(t)}
	s.giverSID, s.giverCode, _ = s.h.DeclareSession(t, "giver")
	s.takerSID, s.takerCode, s.takerAgent = s.h.DeclareSession(t, "taker")
	s.otherSID, s.otherCode, _ = s.h.DeclareSession(t, "bystander")
	s.tid = s.h.OpenThread(t, "Shared secret", 0,
		"giver@workstation#"+s.giverCode, "taker@workstation#"+s.takerCode, "bystander@workstation#"+s.otherCode)
	return s
}

func (s sharedSecretScene) entrust(t *testing.T, recipients []int64) (*http.Response, []byte) {
	t.Helper()
	return testhttp.RtJSON(t, s.h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/secrets", s.tid), map[string]any{
		"secret": sharedSecretValue, "label": "deploy key", "recipient_session_ids": recipients, "ttl_seconds": 600,
	}, s.h.SessionHeaders(s.giverCode))
}

func (s sharedSecretScene) claim(t *testing.T, secretID int64, code string) (*http.Response, []byte) {
	t.Helper()
	return testhttp.RtJSON(t, s.h.Srv, http.MethodPost,
		fmt.Sprintf("/api/v3/threads/%d/secrets/%d/claim", s.tid, secretID), nil, s.h.SessionHeaders(code))
}

func (s sharedSecretScene) entrusted(t *testing.T) int64 {
	t.Helper()
	resp, raw := s.entrust(t, []int64{s.takerSID})
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	if strings.Contains(string(raw), sharedSecretValue) {
		t.Fatal("the answer must not echo the value")
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == 0 {
		t.Fatalf("answer = %s, err = %v", raw, err)
	}
	return out.ID
}

func TestSecretBetweenSessionsIsOnlyObtainedByClaiming(t *testing.T) {
	s := newSharedSecretScene(t)
	secretID := s.entrusted(t)

	resp, raw := testhttp.RtJSON(t, s.h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", s.tid), nil, s.h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if strings.Contains(string(raw), sharedSecretValue) {
		t.Fatal("thread history must never contain the value")
	}
	if want := fmt.Sprintf("Secret entrusted to session %d: deploy key", s.takerSID); !strings.Contains(string(raw), want) {
		t.Fatalf("history must say who received the secret: %s", raw)
	}

	claimRoute := fmt.Sprintf("POST /api/v3/threads/%d/secrets/%d/claim", s.tid, secretID)
	items, cursor := s.h.Deliver(t, s.takerSID, "0.0")
	waiting := false
	for _, it := range items {
		if strings.Contains(it.Content, sharedSecretValue) {
			t.Fatal("the delivered message must not carry the value")
		}
		waiting = waiting || strings.Contains(it.Content, claimRoute)
	}
	if !waiting {
		t.Fatalf("the recipient must be told a secret is waiting; items=%+v", items)
	}
	others, _ := s.h.Deliver(t, s.otherSID, "0.0")
	for _, it := range others {
		if strings.Contains(it.Content, sharedSecretValue) || strings.Contains(it.Content, claimRoute) {
			t.Fatalf("a bystander got %q", it.Content)
		}
	}

	s.h.Ack(t, s.takerSID, cursor)
	if n := s.h.Count(t, `SELECT count(*) FROM secret_plaintexts WHERE secret_id = $1`, secretID); n != 1 {
		t.Fatal("acknowledging the notice must not erase the value before it is claimed")
	}

	resp, raw = s.claim(t, secretID, s.otherCode)
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)

	resp, raw = s.claim(t, secretID, s.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if !strings.Contains(string(raw), sharedSecretValue) {
		t.Fatalf("claim = %s", raw)
	}
	if n := s.h.Count(t, `SELECT count(*) FROM secret_plaintexts WHERE secret_id = $1`, secretID); n != 0 {
		t.Fatal("the value must be destroyed once claimed")
	}

	resp, raw = s.claim(t, secretID, s.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusGone)
	if !strings.Contains(string(raw), "already claimed") {
		t.Fatalf("second claim = %s", raw)
	}
}

func TestSecretBetweenSessionsTwoClaimsAtOnce(t *testing.T) {
	s := newSharedSecretScene(t)
	secretID := s.entrusted(t)
	ctx := context.Background()

	hold, err := s.h.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, `SELECT 1 FROM secret_recipients WHERE secret_id = $1 FOR UPDATE`, secretID); err != nil {
		t.Fatalf("hold recipient row: %v", err)
	}

	var wg sync.WaitGroup
	statuses := make([]int, 2)
	bodies := make([]string, 2)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, raw := s.claim(t, secretID, s.takerCode)
			statuses[i], bodies[i] = resp.StatusCode, string(raw)
		}()
	}
	for deadline := time.Now().Add(10 * time.Second); s.h.Count(t,
		`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) < 2; {
		if time.Now().After(deadline) {
			t.Fatal("both claims should be waiting on the recipient row")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	wg.Wait()

	got := 0
	for i, status := range statuses {
		switch status {
		case http.StatusOK:
			got++
		case http.StatusGone:
			if strings.Contains(bodies[i], sharedSecretValue) {
				t.Fatal("a refused claim must not carry the value")
			}
		default:
			t.Fatalf("claim %d status = %d, body = %s", i, status, bodies[i])
		}
	}
	if got != 1 {
		t.Fatalf("claims that got the value = %d, want 1", got)
	}
}

func TestSecretBetweenSessionsClaimAfterExpiry(t *testing.T) {
	s := newSharedSecretScene(t)
	secretID := s.entrusted(t)
	s.h.Clk.Advance(11 * time.Minute)
	resp, raw := s.claim(t, secretID, s.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusGone)
	if !strings.Contains(string(raw), "expired") || strings.Contains(string(raw), sharedSecretValue) {
		t.Fatalf("late claim = %s", raw)
	}
}

func TestSecretBetweenSessionsRefusals(t *testing.T) {
	s := newSharedSecretScene(t)
	ctx := context.Background()
	outsiderSID, _, _ := s.h.DeclareSession(t, "outsider")

	refused := func(name string, recipients []int64, code string) {
		t.Helper()
		resp, raw := s.entrust(t, recipients)
		testhttp.MustStatus(t, resp, raw, http.StatusConflict)
		if !strings.Contains(string(raw), `"`+code+`"`) || strings.Contains(string(raw), sharedSecretValue) {
			t.Fatalf("%s: %s", name, raw)
		}
	}
	refused("no recipient", nil, "secret_share_refused")
	refused("two recipients", []int64{s.takerSID, s.otherSID}, "secret_share_refused")
	refused("itself", []int64{s.giverSID}, "secret_share_refused")
	refused("outsider", []int64{outsiderSID}, "secret_share_refused")
	refused("unknown", []int64{outsiderSID + 1000}, "secret_share_refused")

	s.h.GrantAvailability(t, s.takerAgent, s.h.TeamID(t), "both", s.takerSID)
	refused("acting for a team", []int64{s.takerSID}, "secret_share_needs_approval")

	var machineID int64
	if err := s.h.Pool.QueryRow(ctx, `
		WITH other AS (
			INSERT INTO users (login, display_name, email) VALUES ('other-owner', 'Other', 'other@example.test') RETURNING id
		)
		INSERT INTO machines (owner_user_id, name, kind) SELECT id, 'elsewhere', 'machine' FROM other RETURNING id
	`).Scan(&machineID); err != nil {
		t.Fatalf("seed another owner: %v", err)
	}
	if _, err := s.h.Pool.Exec(ctx, `UPDATE agents SET machine_id = $1 WHERE id = (SELECT agent_id FROM sessions WHERE id = $2)`, machineID, s.otherSID); err != nil {
		t.Fatalf("move agent: %v", err)
	}
	refused("another owner", []int64{s.otherSID}, "secret_share_needs_approval")

	if n := s.h.Count(t, `SELECT count(*) FROM secrets WHERE thread_id = $1`, s.tid); n != 0 {
		t.Fatalf("a refusal must store nothing, got %d", n)
	}
}
