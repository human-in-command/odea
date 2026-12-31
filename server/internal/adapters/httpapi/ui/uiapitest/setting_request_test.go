package uiapitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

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
