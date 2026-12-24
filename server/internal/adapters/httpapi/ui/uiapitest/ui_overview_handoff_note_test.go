package uiapitest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestOverviewAndPulseHandoffNoteIntegration(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()
	now := h.Clk.Now()

	sid, code, agentID := h.DeclareSession(t, "handoff-writer")

	var handoffID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
		                      trigger_kind, due_at)
		VALUES ($1, $2, 'handoff_note', 'operator', 'owner', 'manual', $3)
		RETURNING id`, sid, agentID, now.Add(10*time.Minute)).Scan(&handoffID); err != nil {
		t.Fatalf("insert handoff_note handoff: %v", err)
	}

	if got := handoffStateOf(t, h, code); got != "handoff_note" {
		t.Fatalf("awaited note: overview handoff %q, want %q", got, "handoff_note")
	}
	if got := pulseHandoffStateOf(t, h, code); got != "handoff_note" {
		t.Fatalf("awaited note: pulse handoff %q, want %q", got, "handoff_note")
	}

	if _, err := h.Pool.Exec(ctx, `
		UPDATE handoffs SET state = 'abandoned', abandoned_at = $2, due_at = NULL WHERE id = $1`,
		handoffID, now); err != nil {
		t.Fatalf("abandon handoff: %v", err)
	}
	if got := handoffStateOf(t, h, code); got != "" {
		t.Fatalf("abandoned note: overview handoff %q, want absent", got)
	}
	if got := pulseHandoffStateOf(t, h, code); got != "" {
		t.Fatalf("abandoned note: pulse handoff %q, want absent", got)
	}
}

func handoffStateOf(t *testing.T, h *testserver.W3Harness, code string) string {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/overview?window_h=3", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var ov struct {
		Window struct {
			Sessions []struct {
				Code    string `json:"code"`
				Handoff *struct {
					State string `json:"state"`
				} `json:"handoff"`
			} `json:"sessions"`
		} `json:"window"`
	}
	if err := json.Unmarshal(raw, &ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	for _, s := range ov.Window.Sessions {
		if s.Code == code && s.Handoff != nil {
			return s.Handoff.State
		}
	}
	return ""
}

func pulseHandoffStateOf(t *testing.T, h *testserver.W3Harness, code string) string {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/pulse", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var pl struct {
		Items []struct {
			Sessions []struct {
				Code    string `json:"code"`
				Handoff *struct {
					State string `json:"state"`
				} `json:"handoff"`
				Hibernated *bool `json:"hibernated"`
			} `json:"sessions"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &pl); err != nil {
		t.Fatalf("decode pulse: %v", err)
	}
	for _, it := range pl.Items {
		for _, s := range it.Sessions {
			if s.Code != code {
				continue
			}
			if s.Hibernated != nil && *s.Hibernated {
				t.Fatalf("pulse session %s: hibernated = true for an awaited note", code)
			}
			if s.Handoff != nil {
				return s.Handoff.State
			}
		}
	}
	return ""
}
