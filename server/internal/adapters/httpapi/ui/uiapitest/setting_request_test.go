package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/shared/apiv3"
)

func (bench *entrustBench) propose(accountID int64, setting, value string, want int) apiv3.SubscriptionRequestRecorded {
	bench.t.Helper()
	raw := bench.call(http.MethodPost, fmt.Sprintf("/api/v3/tool-accounts/%d/setting-requests", accountID),
		map[string]any{"setting": setting, "value": value, "why": "planted reason", "thread_id": bench.thread},
		bench.SessionHeaders(bench.code), want)
	var recorded apiv3.SubscriptionRequestRecorded
	if err := json.Unmarshal(raw, &recorded); err != nil {
		bench.t.Fatal(err)
	}
	return recorded
}

func (bench *entrustBench) answer(requestID int64, verb string, want int) {
	bench.t.Helper()
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/%s", requestID, verb), nil, bench.OpHeaders, want)
}

func (bench *entrustBench) manualMarks(accountID int64) int {
	bench.t.Helper()
	return bench.Count(bench.t, `SELECT count(*) FROM tool_account_choices
		WHERE tool_account_id = $1 AND kind = 'manual_only' AND state = 'confirmed'`, accountID)
}

func TestProposedModeIsAppliedOnlyByItsOwnersAnswer(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)

	bench.propose(work, "mode", "auto", http.StatusConflict)
	asked := bench.propose(work, "mode", "manual", http.StatusCreated)
	if again := bench.propose(work, "mode", "manual", http.StatusOK); again.Created || again.Request.ID != asked.Request.ID {
		t.Fatalf("asked again = %+v", again)
	}
	bench.propose(work, "preferred_tool", "pi", http.StatusConflict)
	card := string(bench.call(http.MethodGet, "/api/v3/ui/for-you", nil, bench.OpHeaders, http.StatusOK))
	for _, want := range []string{`"setting":"mode"`, `"value_before":"auto"`, `"value":"manual"`, `"why":"planted reason"`} {
		if !strings.Contains(card, want) {
			t.Fatalf("card lacks %s: %s", want, card)
		}
	}
	bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/approve", asked.Request.ID), nil,
		bench.SessionHeaders(bench.code), 0)
	if bench.manualMarks(work) != 0 {
		t.Fatal("applied before the owner answered")
	}
	bench.answer(asked.Request.ID, "approve", http.StatusOK)
	if bench.manualMarks(work) != 1 {
		t.Fatal("not applied")
	}
	bench.answer(asked.Request.ID, "approve", http.StatusConflict)
}

func TestProposedSettingChangedMeanwhileOrRefusedChangesNothing(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)

	stale := bench.propose(work, "mode", "manual", http.StatusCreated).Request.ID
	bench.exec(`INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
		VALUES ($1, 'suspended', 'confirmed', $2, 'owner')`, work, bench.Clk.Now())
	bench.answer(stale, "approve", http.StatusConflict)
	if bench.manualMarks(work) != 0 {
		t.Fatal("applied over a setting that had changed")
	}
	refused := bench.propose(work, "mode", "manual", http.StatusCreated).Request.ID
	bench.answer(refused, "refuse", http.StatusOK)
	if bench.manualMarks(work) != 0 {
		t.Fatal("applied although refused")
	}
	history := string(bench.call(http.MethodGet, "/api/v3/ui/for-you/history", nil, bench.OpHeaders, http.StatusOK))
	for _, want := range []string{`"kind":"subscription_request"`, `"setting":"mode"`, `"value":"manual"`, `"outcome":"denied"`, `"outcome":"failed"`} {
		if !strings.Contains(history, want) {
			t.Fatalf("history lacks %s: %s", want, history)
		}
	}
}

func (bench *entrustBench) anotherPerson() map[string]string {
	bench.t.Helper()
	var organizationID int64
	if err := bench.Pool.QueryRow(context.Background(), `SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&organizationID); err != nil {
		bench.t.Fatal(err)
	}
	var invited struct {
		Code string `json:"code"`
	}
	raw := bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/organizations/%d/invitations", organizationID),
		map[string]any{"role": "member", "team_id": bench.TeamID(bench.t)}, bench.OpHeaders, http.StatusCreated)
	if err := json.Unmarshal(raw, &invited); err != nil {
		bench.t.Fatal(err)
	}
	resp, raw := testhttp.RtJSON(bench.t, bench.Srv, http.MethodPost, "/api/v3/ui/invitations/accept",
		map[string]any{"code": invited.Code, "login": "bob", "display_name": "Bob", "personal_code": "bob-secret-code-1234"},
		map[string]string{"X-Odea-Interface": "1"})
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "__Host-odea_interface" {
			return map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "X-Odea-Interface": "1"}
		}
	}
	bench.t.Fatalf("no session for the invited person: %d %s", resp.StatusCode, raw)
	return nil
}

func TestProposedSettingIsOutOfReachOfAnotherPerson(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)
	asked := bench.propose(work, "mode", "manual", http.StatusCreated).Request.ID
	other := bench.anotherPerson()

	if seen := string(bench.call(http.MethodGet, "/api/v3/ui/for-you", nil, other, http.StatusOK)); strings.Contains(seen, "planted reason") {
		t.Fatalf("another person sees the card: %s", seen)
	}
	for _, verb := range []string{"approve", "refuse"} {
		bench.call(http.MethodPost, fmt.Sprintf("/api/v3/ui/subscription-requests/%d/%s", asked, verb), nil, other, http.StatusNotFound)
	}
	if bench.manualMarks(work) != 0 {
		t.Fatal("another person's answer was applied")
	}
	if pending := bench.Count(t, `SELECT count(*) FROM credential_entrustments WHERE id = $1 AND state = 'pending'`, asked); pending != 1 {
		t.Fatal("another person closed the request")
	}
}

func TestExpiredSettingRequestChangesNothing(t *testing.T) {
	bench := newEntrustBench(t)
	work := bench.account("Work", plantedEntrustKey)
	asked := bench.propose(work, "mode", "manual", http.StatusCreated).Request.ID
	bench.Clk.Current = bench.Clk.Current.Add(25 * time.Hour)

	if bench.manualMarks(work) != 0 {
		t.Fatal("applied without an answer")
	}
	bench.answer(asked, "approve", http.StatusGone)
	if closed, err := bench.Orch.ToolAccounts().ExpireSubscriptionRequests(context.Background(), bench.Clk.Now()); err != nil || closed != 1 {
		t.Fatalf("expired = %d, %v", closed, err)
	}
	if bench.manualMarks(work) != 0 {
		t.Fatal("applied after the request expired")
	}
}
