package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
)

// TestSpawnGoldenSourceLevelPropagationPG17 drives the real spawn and handoff
// flows end to end: a launch at --level advanced records the golden source on
// the session row, a handoff without a level inherits it, a handoff with an
// explicit --level overrides it, and both read surfaces (the model-selection
// panel and the sessions list) serve the recorded level.
func TestSpawnGoldenSourceLevelPropagationPG17(t *testing.T) {
	bench := newHandoffBench(t)
	ctx := context.Background()
	pool, srv, opHeaders, handoffAction := bench.pool, bench.srv, bench.opHeaders, bench.handoffAction
	tokOut := struct{ Token string }{bench.token}
	startSpawnedSession := func(actionID int64, sessionKey string) int64 {
		t.Helper()
		sessionID, _ := bench.declare(actionID, sessionKey, nil)
		return sessionID
	}

	checkGolden := func(sessionID, wantActionID int64, wantLevel string) {
		t.Helper()
		var gotAction *int64
		var params []byte
		if err := pool.QueryRow(ctx, `
			SELECT s.spawn_action_id, a.parameters
			FROM sessions s
			LEFT JOIN actions a ON a.id = s.spawn_action_id
			WHERE s.id = $1
		`, sessionID).Scan(&gotAction, &params); err != nil {
			t.Fatalf("read session %d golden source: %v", sessionID, err)
		}
		if gotAction == nil || *gotAction != wantActionID {
			t.Fatalf("session %d spawn_action_id = %v, want %d", sessionID, gotAction, wantActionID)
		}
		if gotLevel := domain.ParseActionLaunchLevel(params); gotLevel != wantLevel {
			t.Fatalf("session %d spawn action level = %q, want %q", sessionID, gotLevel, wantLevel)
		}
	}

	// 1. Spawn at --level advanced: the session row records spawn_action_id
	// pointing at the action carrying the requested level.
	launchResp, launchBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions/launch", map[string]any{
		"machine": "workstation-golden",
		"tool":    "gemini",
		"level":   "advanced",
		"role":    "golden-pred",
		"new_thread": map[string]any{
			"subject": "Golden source propagation",
		},
	}, opHeaders)
	if launchResp.StatusCode != http.StatusCreated {
		t.Fatalf("launch status=%d body=%s", launchResp.StatusCode, string(launchBody))
	}
	var launchOut struct {
		ActionID int64 `json:"action_id"`
	}
	_ = json.Unmarshal(launchBody, &launchOut)
	if launchOut.ActionID <= 0 {
		t.Fatalf("launch returned no action id: %s", string(launchBody))
	}
	predID := startSpawnedSession(launchOut.ActionID, "golden-s1-key")
	checkGolden(predID, launchOut.ActionID, "advanced")

	// 2. Handoff without a level: the successor spawn action inherits the
	// predecessor's requested level and the successor points to it via spawn_action_id.
	h1Resp, h1Body := testhttp.RtJSON(t, srv, http.MethodPost, fmt.Sprintf("/api/v3/sessions/%d/handoffs", predID), map[string]any{
		"reason": "golden source inheritance check",
	}, map[string]string{
		"X-Odea-Token":   tokOut.Token,
		"X-Odea-Session": fmt.Sprintf("%d", predID),
	})
	if h1Resp.StatusCode != http.StatusCreated {
		t.Fatalf("request handoff status=%d body=%s", h1Resp.StatusCode, string(h1Body))
	}
	succ1Action := handoffAction(predID, "## In progress\nGolden source successor brief.\n## Next steps\nConfirm the level survived the handoff.", "")
	succ1ID := startSpawnedSession(succ1Action, "golden-s2-key")
	checkGolden(succ1ID, succ1Action, "advanced")

	// 3. Handoff with an explicit --level basic: the explicit level overrides
	// the inherited one.
	h2Resp, h2Body := testhttp.RtJSON(t, srv, http.MethodPost, fmt.Sprintf("/api/v3/sessions/%d/handoffs", succ1ID), map[string]any{
		"level":  "basic",
		"reason": "golden source override check",
	}, map[string]string{
		"X-Odea-Token":   tokOut.Token,
		"X-Odea-Session": fmt.Sprintf("%d", succ1ID),
	})
	if h2Resp.StatusCode != http.StatusCreated {
		t.Fatalf("request leveled handoff status=%d body=%s", h2Resp.StatusCode, string(h2Body))
	}
	succ2Action := handoffAction(succ1ID, "## In progress\nDowngraded successor brief.\n## Next steps\nConfirm the explicit level won.", "")
	succ2ID := startSpawnedSession(succ2Action, "golden-s3-key")
	checkGolden(succ2ID, succ2Action, "basic")

	// 4. The model-selection panel serves the recorded levels.
	codeOf := func(sessionID int64) string {
		t.Helper()
		var code string
		if err := pool.QueryRow(ctx, `SELECT code FROM sessions WHERE id = $1`, sessionID).Scan(&code); err != nil {
			t.Fatalf("read session %d code: %v", sessionID, err)
		}
		return code
	}
	panelResp, panelBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/model-selection/panel", nil, opHeaders)
	if panelResp.StatusCode != http.StatusOK {
		t.Fatalf("GET panel status=%d body=%s", panelResp.StatusCode, string(panelBody))
	}
	var panel struct {
		Sessions []struct {
			Code           string `json:"code"`
			RequestedLevel string `json:"requested_level"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(panelBody, &panel); err != nil {
		t.Fatalf("unmarshal panel: %v", err)
	}
	panelLevels := map[string]string{}
	for _, s := range panel.Sessions {
		panelLevels[s.Code] = s.RequestedLevel
	}
	if got := panelLevels[codeOf(succ1ID)]; got != "advanced" {
		t.Fatalf("panel successor requested_level = %q, want advanced (all=%v)", got, panelLevels)
	}
	if got := panelLevels[codeOf(succ2ID)]; got != "basic" {
		t.Fatalf("panel downgraded successor requested_level = %q, want basic (all=%v)", got, panelLevels)
	}

	// 5. The sessions lists serve the recorded levels too.
	uiSessResp, uiSessBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/sessions", nil, opHeaders)
	if uiSessResp.StatusCode != http.StatusOK {
		t.Fatalf("GET ui sessions status=%d body=%s", uiSessResp.StatusCode, string(uiSessBody))
	}
	var uiSessions struct {
		Sessions []struct {
			ID             int64   `json:"id"`
			RequestedLevel *string `json:"requested_level"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(uiSessBody, &uiSessions); err != nil {
		t.Fatalf("unmarshal ui sessions: %v", err)
	}
	uiLevels := map[int64]string{}
	for _, s := range uiSessions.Sessions {
		if s.RequestedLevel != nil {
			uiLevels[s.ID] = *s.RequestedLevel
		}
	}
	if got := uiLevels[succ1ID]; got != "advanced" {
		t.Fatalf("ui sessions successor requested_level = %q, want advanced (all=%v)", got, uiLevels)
	}
	if got := uiLevels[succ2ID]; got != "basic" {
		t.Fatalf("ui sessions downgraded successor requested_level = %q, want basic (all=%v)", got, uiLevels)
	}

	plainResp, plainBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/sessions", nil, opHeaders)
	if plainResp.StatusCode != http.StatusOK {
		t.Fatalf("GET sessions status=%d body=%s", plainResp.StatusCode, string(plainBody))
	}
	if !containsSessionID(plainBody, succ2ID) {
		t.Fatalf("GET sessions does not list successor %d: %s", succ2ID, string(plainBody))
	}
}

func containsSessionID(body []byte, sessionID int64) bool {
	var listing struct {
		Sessions []struct {
			ID int64 `json:"id"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(body, &listing); err != nil {
		return false
	}
	for _, s := range listing.Sessions {
		if s.ID == sessionID {
			return true
		}
	}
	return false
}
