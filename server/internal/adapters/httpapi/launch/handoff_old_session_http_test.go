package launch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

func TestHandedOverOldSessionCommandsRefusedHTTPPG17(t *testing.T) {
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()

	predID, predCode, agentID := harness.DeclareSession(t, "handoff-old")
	succID, succCode, _ := harness.DeclareSession(t, "handoff-new")
	threadID := harness.OpenThread(t, "Handoff guard", 0, "handoff-old@workstation#"+predCode)
	otherThreadID := harness.OpenThread(t, "Other thread", 0, "handoff-new@workstation#"+succCode)

	orchRepo := postgres.NewOrchestrationRepo(harness.Pool)
	due := harness.Clk.Now().Add(5 * time.Minute)
	handoff, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID:       predID,
		AgentID:         agentID,
		State:           domain.HandoffStateLaunch,
		RequesterKind:   "operator",
		RequesterHandle: "owner",
		OwnerUserID:     &harness.OwnerUserID,
		HandoffNote:     "taking over",
		RequestedAt:     harness.Clk.Now(),
		DueAt:           &due,
		TriggerKind:     "manual",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}

	predHeadersByID := harness.SessionHeaders(strconv.FormatInt(predID, 10))
	preResp, preBody := testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/threads", nil, predHeadersByID)
	testhttp.MustStatus(t, preResp, preBody, http.StatusOK)

	done, _, err := orchRepo.CompleteHandoffAttachment(ctx, handoff.ID, predID, agentID, succID, "relay", nil, harness.Clk.Now())
	if err != nil || !done {
		t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
	}

	assertRefused := func(label, method, path string, body any) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, harness.Srv, method, path, body, predHeadersByID)
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("%s: status=%d body=%s, want 409", label, resp.StatusCode, string(raw))
		}
		var payload apiv3.ErrorResponse
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("%s: decode %s: %v", label, string(raw), err)
		}
		if payload.Error != apiv3.CodeHandoffCompleted {
			t.Fatalf("%s: code=%q, want %q", label, payload.Error, apiv3.CodeHandoffCompleted)
		}
		if !strings.Contains(strings.ToLower(payload.Why), "you handed over, end your turn") {
			t.Fatalf("%s: why=%q does not tell session to end its turn", label, payload.Why)
		}
	}

	assertRefused("join thread", http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/join", otherThreadID), map[string]any{"reason": "check"})
	assertRefused("write thread", http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", threadID), map[string]any{"content": "duplicate work"})
	assertRefused("list threads", http.MethodGet, "/api/v3/threads", nil)

	succResp, succBody := testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/threads", nil, harness.SessionHeaders(predCode))
	testhttp.MustStatus(t, succResp, succBody, http.StatusOK)

	succByIDResp, succByIDBody := testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/threads", nil, harness.SessionHeaders(strconv.FormatInt(succID, 10)))
	testhttp.MustStatus(t, succByIDResp, succByIDBody, http.StatusOK)

	closeResp, closeBody := testhttp.RtJSON(t, harness.Srv, http.MethodDelete, fmt.Sprintf("/api/v3/sessions/%d", predID), map[string]any{"reason": "done"}, predHeadersByID)
	testhttp.MustStatus(t, closeResp, closeBody, http.StatusOK)
}
