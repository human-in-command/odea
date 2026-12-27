package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// The typed UI action DTOs must reproduce the exact JSON contract of the
// previous untyped literals: same keys, nulls for nullable fields, omitempty
// for optional ones, and [] for non-nil result slices.
func TestUIActionDTOsJSONContract(t *testing.T) {
	// Terminate batch: failed entries carry status/reason, done ones state/action_id.
	failed := TerminateBatchResult{SessionID: 1, Status: 500, Code: "internal_error", Reason: "orchestration not configured"}
	if failed.OK {
		t.Fatal("failed result must have ok=false")
	}
	rawF, _ := json.Marshal(failed)
	if !strings.Contains(string(rawF), `"ok":false`) || !strings.Contains(string(rawF), `"code":"internal_error"`) {
		t.Fatalf("failed terminate result: %s", rawF)
	}
	batch := TerminateBatchResponse{Results: make([]TerminateBatchResult, 0), Done: 0, Refused: 0}
	rawB, _ := json.Marshal(batch)
	if !strings.Contains(string(rawB), `"results":[]`) {
		t.Fatalf("empty batch must serialize []: %s", rawB)
	}
	actionID := int64(42)
	done := TerminateBatchResult{SessionID: 2, OK: true, State: "requested", ActionID: &actionID}
	rawD, _ := json.Marshal(done)
	if !strings.Contains(string(rawD), `"ok":true`) || !strings.Contains(string(rawD), `"action_id":42`) || !strings.Contains(string(rawD), `"state":"requested"`) {
		t.Fatalf("done terminate result: %s", rawD)
	}

	// Handoff batch: same shape discipline.
	hid := int64(7)
	hb := HandoffBatchResult{SessionID: 3, OK: true, HandoffID: &hid, State: "requested"}
	rawH, _ := json.Marshal(hb)
	if !strings.Contains(string(rawH), `"ok":true`) || !strings.Contains(string(rawH), `"handoff_id":7`) || strings.Contains(string(rawH), `"status"`) {
		t.Fatalf("handoff result must omit status when absent: %s", rawH)
	}

	// Handoff note: null deposited_at, body and handoff_note mirror each other.
	note := HandoffNoteResponse{ID: 1, SessionID: 2, State: "deposited", Body: "n", HandoffNote: "n"}
	rawN, _ := json.Marshal(note)
	if !strings.Contains(string(rawN), `"deposited_at":null`) || !strings.Contains(string(rawN), `"handoff_note":"n"`) {
		t.Fatalf("handoff note: %s", rawN)
	}

	// Close action: seen and terminal branches.
	rawS, _ := json.Marshal(CloseActionSeenResponse{ID: 4, Type: "session_permission", State: "requested", Seen: true})
	if !strings.Contains(string(rawS), `"seen":true`) {
		t.Fatalf("seen response: %s", rawS)
	}
	term := CloseActionResponse{ID: 4, Type: "session_compact", State: "done", FinishedAt: actionFinishedAt(time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC))}
	rawT, _ := json.Marshal(term)
	if !strings.Contains(string(rawT), `"finished_at":"2026-12-15T20:00:00Z"`) {
		t.Fatalf("terminal response: %s", rawT)
	}

	// Installation code: machine omitted unless set.
	inst := InstallationCodeResponse{Code: "ABCD-EFGH", ExpiresAt: "2026-12-15T20:10:00Z", ExpiresIn: 600,
		Commands: map[string]string{"unix": "curl", "windows": "irm"}}
	rawI, _ := json.Marshal(inst)
	if strings.Contains(string(rawI), `"machine"`) {
		t.Fatalf("machine must be omitted when unset: %s", rawI)
	}
	inst.Machine = "host-a"
	rawI2, _ := json.Marshal(inst)
	if !strings.Contains(string(rawI2), `"machine":"host-a"`) {
		t.Fatalf("machine must appear when set: %s", rawI2)
	}

	// Role/effort responses keep their exact key sets.
	rawR, _ := json.Marshal(SetSessionRoleResponse{ID: 9, SessionID: 9, Code: "abcde", Role: "dev"})
	for _, want := range []string{`"id":9`, `"session_id":9`, `"code":"abcde"`, `"role":"dev"`} {
		if !strings.Contains(string(rawR), want) {
			t.Fatalf("role response missing %s: %s", want, rawR)
		}
	}
	rawE, _ := json.Marshal(SetSessionEffortResponse{ID: 11, ActionID: 11, State: "requested", SessionID: 9, Reasoning: "high"})
	if !strings.Contains(string(rawE), `"action_id":11`) || !strings.Contains(string(rawE), `"reasoning":"high"`) {
		t.Fatalf("effort response: %s", rawE)
	}
}

func TestHandleUIHandoffsBatchReturnsServerLine(t *testing.T) {
	due := time.Date(2026, 12, 27, 10, 15, 0, 0, time.UTC)
	pausedParams, _ := json.Marshal(map[string]any{"fallback_credit": true})
	handler := NewHandler(Deps{
		RequestHandoff: func(_ context.Context, _ domain.Actor, sessionID int64) (domain.Handoff, error) {
			if sessionID == 1 {
				return domain.Handoff{ID: 11, SessionID: 1, State: domain.HandoffStateLaunch, DueAt: &due, Parameters: pausedParams}, nil
			}
			return domain.Handoff{ID: 12, SessionID: 2, State: domain.HandoffStateNote, DueAt: &due}, nil
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/sessions/handoffs", bytes.NewBufferString(`{"sessions":[1,2]}`))
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "owner", PlatformAdmin: true}
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	handler.handleUIHandoffsBatch(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp HandoffBatchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Done != 2 || resp.Refused != 0 || len(resp.Results) != 2 {
		t.Fatalf("unexpected batch summary: %+v", resp)
	}
	if resp.Results[0].State != domain.HandoffStateLaunch ||
		resp.Results[0].Line != "paused on credit — successor launch queued immediately without a handoff note" {
		t.Fatalf("result[0] = %+v", resp.Results[0])
	}
	if resp.Results[1].State != domain.HandoffStateNote ||
		resp.Results[1].Line != "writing its handoff note (before 10:15 UTC)" {
		t.Fatalf("result[1] = %+v", resp.Results[1])
	}
}
