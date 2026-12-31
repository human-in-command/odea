package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
	"odea/shared/keyfingerprint"
)

const plantedEntrustKey = "planted-test-key-0123456789abcdef"

type entrustBench struct {
	*testserver.W3Harness
	t         *testing.T
	code      string
	thread    int64
	responses strings.Builder
}

func newEntrustBench(t *testing.T) *entrustBench {
	t.Helper()
	bench := &entrustBench{W3Harness: testserver.SetupW3Harness(t), t: t}
	_, code, _ := bench.DeclareSession(t, "asker")
	bench.code = code
	bench.thread = bench.OpenThread(t, "Entrust a key", 0, "asker@workstation#"+code)
	bench.exec(`UPDATE machine_tokens SET last_used_at = $1 WHERE machine_id = $2`, bench.Clk.Now(), bench.MachineID)
	bench.exec(`INSERT INTO installations (machine_id, tool, capabilities) VALUES ($1, 'pi',
		'{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}')`, bench.MachineID)
	return bench
}

func (bench *entrustBench) exec(query string, args ...any) {
	bench.t.Helper()
	if _, err := bench.Pool.Exec(context.Background(), query, args...); err != nil {
		bench.t.Fatal(err)
	}
}

func (bench *entrustBench) account(label, key string) int64 {
	bench.t.Helper()
	identity, ok := keyfingerprint.Identity("anthropic", key)
	if !ok {
		bench.t.Fatal("no identity")
	}
	var accountID int64
	if err := bench.Pool.QueryRow(context.Background(), `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, access_mode, credential_custody, capabilities)
		VALUES ($1, 'anthropic', $2, 'api', $3, 'api_key', 'external_tool',
			jsonb_build_object('machines', jsonb_build_object('workstation',
				jsonb_build_object('key', $3::text, 'entrusts_key', true))))
		RETURNING id`, bench.OwnerUserID, label, identity).Scan(&accountID); err != nil {
		bench.t.Fatal(err)
	}
	return accountID
}

func (bench *entrustBench) call(method, path string, body map[string]any, headers map[string]string, want int) []byte {
	bench.t.Helper()
	var payload any
	if body != nil {
		payload = body
	}
	resp, raw := testhttp.RtJSON(bench.t, bench.Srv, method, path, payload, headers)
	bench.responses.Write(raw)
	if want != 0 && resp.StatusCode != want || want == 0 && (resp.StatusCode < 400 || resp.StatusCode >= 500) {
		bench.t.Fatalf("%s %s: status=%d body=%s, want %d", method, path, resp.StatusCode, raw, want)
	}
	return raw
}

func (bench *entrustBench) ask(accountID int64) int64 {
	bench.t.Helper()
	raw := bench.call(http.MethodPost, fmt.Sprintf("/api/v3/tool-accounts/%d/key-entrustments", accountID),
		map[string]any{"machine": "workstation", "thread_id": bench.thread}, bench.SessionHeaders(bench.code), http.StatusCreated)
	var recorded apiv3.KeyEntrustmentRecorded
	if err := json.Unmarshal(raw, &recorded); err != nil {
		bench.t.Fatal(err)
	}
	return recorded.Entrustment.ID
}

func (bench *entrustBench) approve(requestID int64) (actionID int64) {
	bench.t.Helper()
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", requestID), nil, bench.OpHeaders, http.StatusOK)
	bench.call(http.MethodGet, "/api/v3/connector/actions?wait=0", nil, bench.MachHeaders, http.StatusOK)
	if err := bench.Pool.QueryRow(context.Background(), `SELECT action_id FROM credential_entrustments WHERE id = $1`, requestID).Scan(&actionID); err != nil {
		bench.t.Fatal(err)
	}
	return actionID
}

func (bench *entrustBench) send(actionID int64, key string, headers map[string]string, want int) {
	bench.t.Helper()
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/key", actionID), map[string]any{"key": key}, headers, want)
}

func (bench *entrustBench) kept() int {
	bench.t.Helper()
	return bench.Count(bench.t, `SELECT count(*) FROM tool_accounts WHERE credential_custody = 'odea_managed'`)
}

func (bench *entrustBench) nowhereInClear(key string) {
	bench.t.Helper()
	rows, err := bench.Pool.Query(context.Background(), `
		SELECT format('SELECT count(*) FROM %I WHERE %I::text LIKE $1', table_name, column_name)
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND data_type IN ('text', 'jsonb', 'ARRAY', 'character varying')`)
	if err != nil {
		bench.t.Fatal(err)
	}
	var searches []string
	for rows.Next() {
		var search string
		if err := rows.Scan(&search); err != nil {
			bench.t.Fatal(err)
		}
		searches = append(searches, search)
	}
	rows.Close()
	for _, search := range searches {
		if found := bench.Count(bench.t, search, "%"+key+"%"); found != 0 {
			bench.t.Errorf("the key is in clear: %s", search)
		}
	}
	if strings.Contains(bench.responses.String(), key) || strings.Contains(bench.Logs.String(), key) {
		bench.t.Error("the key is in a response or a log")
	}
}

func TestEntrustedKeyIsStoredOnceAfterTheOwnerSaysYes(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)
	requestID := bench.ask(work)
	answer := fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", requestID)

	bench.send(999999, plantedEntrustKey, bench.MachHeaders, http.StatusNotFound)
	bench.call(http.MethodPost, answer, nil, bench.SessionHeaders(bench.code), 0)
	bench.call(http.MethodPost, answer, nil, bench.MachHeaders, 0)
	if bench.kept() != 0 {
		t.Fatal("stored without the owner's yes")
	}

	actionID := bench.approve(requestID)
	other := testhttp.EnrollLaunchScopeMachine(t, &testhttp.Lot1aPGHarness{Srv: bench.Srv, OpHeaders: bench.OpHeaders}, "laptop")
	bench.send(actionID, plantedEntrustKey, other, 0)
	bench.send(actionID, plantedEntrustKey, bench.SessionHeaders(bench.code), 0)
	if bench.kept() != 0 {
		t.Fatal("stored from another machine")
	}

	bench.send(actionID, plantedEntrustKey, bench.MachHeaders, http.StatusOK)
	if bench.kept() != 1 {
		t.Fatal("the key was not stored")
	}
	bench.send(actionID, plantedEntrustKey, bench.MachHeaders, http.StatusConflict)
	bench.call(http.MethodPost, answer, nil, bench.OpHeaders, http.StatusConflict)
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/result", actionID),
		map[string]any{"status": "failed", "detail": plantedEntrustKey}, bench.MachHeaders, http.StatusOK)
	if done := bench.Count(t, `SELECT count(*) FROM credential_entrustments WHERE id = $1 AND state = 'done'`, requestID); done != 1 {
		t.Error("a late failure report undid a stored key")
	}
	bench.nowhereInClear(plantedEntrustKey)
}

func TestKeyOfAnotherSubscriptionIsNotStored(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)
	const otherKey = "planted-test-key-fedcba9876543210"
	bench.account("Other", otherKey)
	actionID := bench.approve(bench.ask(work))

	bench.send(actionID, otherKey, bench.MachHeaders, http.StatusConflict)
	if bench.kept() != 0 {
		t.Fatal("another subscription's key was stored")
	}
	if failed := bench.Count(t, `SELECT count(*) FROM credential_entrustments WHERE state = 'failed' AND failure = 'fingerprint_mismatch'`); failed != 1 {
		t.Error("the request does not say the fingerprint differs")
	}
	bench.send(actionID, plantedEntrustKey, bench.MachHeaders, http.StatusConflict)
	bench.nowhereInClear(otherKey)
}

func TestExpiredEntrustmentStoresNothing(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)

	unanswered := bench.ask(work)
	bench.Clk.Current = bench.Clk.Current.Add(25 * time.Hour)
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", unanswered), nil, bench.OpHeaders, http.StatusGone)

	bench.exec(`UPDATE credential_entrustments SET state = 'expired', closed_at = now() WHERE id = $1`, unanswered)
	bench.exec(`UPDATE machine_tokens SET last_used_at = $1 WHERE machine_id = $2`, bench.Clk.Now(), bench.MachineID)
	actionID := bench.approve(bench.ask(work))
	bench.Clk.Current = bench.Clk.Current.Add(6 * time.Minute)
	bench.send(actionID, plantedEntrustKey, bench.MachHeaders, http.StatusConflict)
	if bench.kept() != 0 {
		t.Fatal("stored after the approval expired")
	}
}

func TestChangedToolListIsShownAgainThenAccepted(t *testing.T) {
	bench := newEntrustBench(t)
	requestID := bench.ask(bench.account("Work", plantedEntrustKey))
	answer := fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", requestID)
	bench.exec(`INSERT INTO installations (machine_id, tool, capabilities) VALUES ($1, 'opencode',
		'{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"tool_managed"}]}')`, bench.MachineID)

	bench.call(http.MethodPost, answer, nil, bench.OpHeaders, http.StatusConflict)
	card := bench.call(http.MethodGet, "/api/v3/ui/for-you", nil, bench.OpHeaders, http.StatusOK)
	if !strings.Contains(string(card), `"stops_tools":["opencode"]`) {
		t.Fatalf("the reloaded card does not name the tool that would stop: %s", card)
	}
	bench.call(http.MethodPost, answer, nil, bench.OpHeaders, http.StatusOK)
}

func TestMachineDoesNotReceiveTheActionOfAnExpiredApproval(t *testing.T) {
	bench := newEntrustBench(t)
	requestID := bench.ask(bench.account("Work", plantedEntrustKey))
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", requestID), nil, bench.OpHeaders, http.StatusOK)
	bench.Clk.Current = bench.Clk.Current.Add(6 * time.Minute)
	if closed, err := bench.Orch.ToolAccounts().ExpireSubscriptionRequests(context.Background(), bench.Clk.Now()); err != nil || closed != 1 {
		t.Fatalf("expired = %d, %v", closed, err)
	}
	raw := bench.call(http.MethodGet, "/api/v3/connector/actions?wait=0", nil, bench.MachHeaders, http.StatusOK)
	var claimed apiv3.ConnectorActionsResponse
	if err := json.Unmarshal(raw, &claimed); err != nil {
		t.Fatal(err)
	}
	for _, action := range claimed.Actions {
		if action.Type == apiv3.ActionAccountCredentialEntrust {
			t.Fatal("the machine still receives the action of an expired approval")
		}
	}
	quotas := bench.call(http.MethodGet, "/api/v3/ui/quotas", nil, bench.OpHeaders, http.StatusOK)
	if !strings.Contains(string(quotas), `"key_entrustment":{"state":"expired"`) {
		t.Error("the subscription does not say the request expired")
	}
}

func TestSettledEntrustmentIsReadInHistoryWithItsReason(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)
	const otherKey = "planted-test-key-fedcba9876543210"
	bench.account("Other", otherKey)

	entries := func() []map[string]any {
		var history struct {
			Entries []map[string]any `json:"entries"`
		}
		raw := bench.call(http.MethodGet, "/api/v3/ui/for-you/history", nil, bench.OpHeaders, http.StatusOK)
		if err := json.Unmarshal(raw, &history); err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(history.Entries, func(entry map[string]any) bool { return entry["kind"] != "subscription_request" })
	}

	requestID := bench.ask(work)
	if got := entries(); len(got) != 0 {
		t.Fatalf("a pending request is in history: %v", got)
	}
	actionID := bench.approve(requestID)
	if got := entries(); len(got) != 1 || got[0]["sub_state"] != "approved" {
		t.Fatalf("the accepted request: %v", got)
	}
	bench.send(actionID, otherKey, bench.MachHeaders, http.StatusConflict)
	got := entries()
	if len(got) != 1 || got[0]["outcome"] != "failed" || got[0]["summary"] != "fingerprint_mismatch" || got[0]["title"] != "Work" {
		t.Fatalf("the failed request: %v", got)
	}
}
