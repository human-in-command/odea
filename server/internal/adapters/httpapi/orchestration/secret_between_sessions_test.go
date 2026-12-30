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
	harness                         *testserver.W3Harness
	tid                             int64
	giverSID, takerSID, otherSID    int64
	giverCode, takerCode, otherCode string
	takerAgent                      int64
}

func newSharedSecretScene(t *testing.T) sharedSecretScene {
	t.Helper()
	scene := sharedSecretScene{harness: testserver.SetupW3Harness(t)}
	scene.giverSID, scene.giverCode, _ = scene.harness.DeclareSession(t, "giver")
	scene.takerSID, scene.takerCode, scene.takerAgent = scene.harness.DeclareSession(t, "taker")
	scene.otherSID, scene.otherCode, _ = scene.harness.DeclareSession(t, "bystander")
	scene.tid = scene.harness.OpenThread(t, "Shared secret", 0,
		"giver@workstation#"+scene.giverCode, "taker@workstation#"+scene.takerCode, "bystander@workstation#"+scene.otherCode)
	return scene
}

func (scene sharedSecretScene) entrust(t *testing.T, recipients []int64) (*http.Response, []byte) {
	t.Helper()
	return testhttp.RtJSON(t, scene.harness.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/secrets", scene.tid), map[string]any{
		"secret": sharedSecretValue, "label": "deploy key", "recipient_session_ids": recipients, "ttl_seconds": 600,
	}, scene.harness.SessionHeaders(scene.giverCode))
}

func (scene sharedSecretScene) claim(t *testing.T, secretID int64, code string) (*http.Response, []byte) {
	t.Helper()
	return testhttp.RtJSON(t, scene.harness.Srv, http.MethodPost,
		fmt.Sprintf("/api/v3/threads/%d/secrets/%d/claim", scene.tid, secretID), nil, scene.harness.SessionHeaders(code))
}

func (scene sharedSecretScene) entrusted(t *testing.T) int64 {
	t.Helper()
	resp, raw := scene.entrust(t, []int64{scene.takerSID})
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
	scene := newSharedSecretScene(t)
	secretID := scene.entrusted(t)

	resp, raw := testhttp.RtJSON(t, scene.harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", scene.tid), nil, scene.harness.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if strings.Contains(string(raw), sharedSecretValue) {
		t.Fatal("thread history must never contain the value")
	}
	if want := fmt.Sprintf("Secret entrusted to session %d: deploy key", scene.takerSID); !strings.Contains(string(raw), want) {
		t.Fatalf("history must say who received the secret: %s", raw)
	}

	claimRoute := fmt.Sprintf("POST /api/v3/threads/%d/secrets/%d/claim", scene.tid, secretID)
	items, cursor := scene.harness.Deliver(t, scene.takerSID, "0.0")
	waiting := false
	for _, item := range items {
		if strings.Contains(item.Content, sharedSecretValue) {
			t.Fatal("the delivered message must not carry the value")
		}
		waiting = waiting || strings.Contains(item.Content, claimRoute)
	}
	if !waiting {
		t.Fatalf("the recipient must be told a secret is waiting; items=%+v", items)
	}
	others, _ := scene.harness.Deliver(t, scene.otherSID, "0.0")
	for _, item := range others {
		if strings.Contains(item.Content, sharedSecretValue) || strings.Contains(item.Content, claimRoute) {
			t.Fatalf("a bystander got %q", item.Content)
		}
	}

	scene.harness.Ack(t, scene.takerSID, cursor)
	if count := scene.harness.Count(t, `SELECT count(*) FROM secret_plaintexts WHERE secret_id = $1`, secretID); count != 1 {
		t.Fatal("acknowledging the notice must not erase the value before it is claimed")
	}

	resp, raw = scene.claim(t, secretID, scene.otherCode)
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)

	resp, raw = scene.claim(t, secretID, scene.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if !strings.Contains(string(raw), sharedSecretValue) {
		t.Fatalf("claim = %s", raw)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if count := scene.harness.Count(t, `SELECT count(*) FROM secret_plaintexts WHERE secret_id = $1`, secretID); count != 0 {
		t.Fatal("the value must be destroyed once claimed")
	}

	resp, raw = scene.claim(t, secretID, scene.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusGone)
	if !strings.Contains(string(raw), "already claimed") {
		t.Fatalf("second claim = %s", raw)
	}
}

func TestSecretBetweenSessionsTwoClaimsAtOnce(t *testing.T) {
	scene := newSharedSecretScene(t)
	secretID := scene.entrusted(t)
	ctx := context.Background()

	hold, err := scene.harness.Pool.Begin(ctx)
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
			resp, raw := scene.claim(t, secretID, scene.takerCode)
			statuses[i], bodies[i] = resp.StatusCode, string(raw)
		}()
	}
	for deadline := time.Now().Add(10 * time.Second); scene.harness.Count(t,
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
	scene := newSharedSecretScene(t)
	secretID := scene.entrusted(t)
	scene.harness.Clk.Advance(11 * time.Minute)
	resp, raw := scene.claim(t, secretID, scene.takerCode)
	testhttp.MustStatus(t, resp, raw, http.StatusGone)
	if !strings.Contains(string(raw), "expired") || strings.Contains(string(raw), sharedSecretValue) {
		t.Fatalf("late claim = %s", raw)
	}
}

func TestSecretBetweenSessionsRefusals(t *testing.T) {
	scene := newSharedSecretScene(t)
	ctx := context.Background()
	outsiderSID, _, _ := scene.harness.DeclareSession(t, "outsider")

	refused := func(name string, recipients []int64, code string) {
		t.Helper()
		resp, raw := scene.entrust(t, recipients)
		testhttp.MustStatus(t, resp, raw, http.StatusConflict)
		if !strings.Contains(string(raw), `"`+code+`"`) || strings.Contains(string(raw), sharedSecretValue) {
			t.Fatalf("%s: %s", name, raw)
		}
	}
	refused("no recipient", nil, "secret_share_refused")
	refused("two recipients", []int64{scene.takerSID, scene.otherSID}, "secret_share_refused")
	refused("itself", []int64{scene.giverSID}, "secret_share_refused")
	refused("outsider", []int64{outsiderSID}, "secret_share_refused")
	refused("unknown", []int64{outsiderSID + 1000}, "secret_share_refused")

	scene.harness.GrantAvailability(t, scene.takerAgent, scene.harness.TeamID(t), "both", scene.takerSID)
	refused("acting for a team", []int64{scene.takerSID}, "secret_share_needs_approval")

	var machineID int64
	if err := scene.harness.Pool.QueryRow(ctx, `
		WITH other AS (
			INSERT INTO users (login, display_name, email) VALUES ('other-owner', 'Other', 'other@example.test') RETURNING id
		)
		INSERT INTO machines (owner_user_id, name, kind) SELECT id, 'elsewhere', 'machine' FROM other RETURNING id
	`).Scan(&machineID); err != nil {
		t.Fatalf("seed another owner: %v", err)
	}
	if _, err := scene.harness.Pool.Exec(ctx, `UPDATE agents SET machine_id = $1 WHERE id = (SELECT agent_id FROM sessions WHERE id = $2)`, machineID, scene.otherSID); err != nil {
		t.Fatalf("move agent: %v", err)
	}
	refused("another owner", []int64{scene.otherSID}, "secret_share_needs_approval")

	if count := scene.harness.Count(t, `SELECT count(*) FROM secrets WHERE thread_id = $1`, scene.tid); count != 0 {
		t.Fatalf("a refusal must store nothing, got %d", count)
	}
}
