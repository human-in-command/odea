package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// The tests in this file prove that the typed responses of the telemetry,
// logins and reconnects routes write the exact same bytes as the maps they
// replaced. Free JSON by nature: front_server.recents entries in
// uiTelemetryFrontServer (map[string]json.RawMessage).

func telemetryWireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
}

func assertTelemetrySameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	if b, a := telemetryWireBytes(t, before), telemetryWireBytes(t, after); b != a {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, b, a)
	}
}

func TestUITelemetryAcceptedWireUnchanged(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 2, 50} {
		assertTelemetrySameWire(t, "accepted",
			map[string]any{"accepted": n},
			telemetryAcceptedResponse{Accepted: n},
		)
	}
}

func TestFirstRawSlogAttrFormatsValues(t *testing.T) {
	t.Parallel()
	ev := map[string]json.RawMessage{
		"status": json.RawMessage("null"),
		"statut": json.RawMessage(" 12 "),
	}
	var textBuf bytes.Buffer
	textLog := slog.New(slog.NewTextHandler(&textBuf, nil))
	textLog.Info("e", httpx.FirstRawSlogAttr("status", ev, "status", "statut"), httpx.FirstRawSlogAttr("missing", ev, "missing"))
	if got := textBuf.String(); !strings.Contains(got, "status=12") || !strings.Contains(got, "missing=<nil>") {
		t.Fatalf("text log = %q, want status=12 and missing=<nil>", got)
	}
}

func TestUITelemetryNilCollectorSnapshotWireUnchanged(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 10, 0, 0, 123, time.UTC)
	var nilCollector *httpx.UiTelemetryCollector
	before := map[string]any{
		"server_time": now.UTC().Format(time.RFC3339Nano),
		"uptime_s":    0.0,
		"back":        map[string]any{"routes": []any{}},
		"front_server": map[string]any{
			"total_events": 0,
			"by_kind_view": []any{},
			"recents":      []any{},
		},
	}
	assertTelemetrySameWire(t, "nil collector snapshot", before, nilCollector.Snapshot(now))
}

func TestUITelemetrySnapshotAndResetWireUnchanged(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	now := start.Add(12500 * time.Millisecond)

	c := httpx.NewUITelemetryCollector(start)
	c.RecordHTTP("GET", "/api/v3/threads", "/api/v3/threads", 200, 15*time.Millisecond)
	c.RecordHTTP("GET", "/api/v3/threads", "/api/v3/threads", 500, 45*time.Millisecond)
	c.RecordHTTP("POST", "/api/v3/ui/logins/{login_id}/seen", "/api/v3/ui/logins/1/seen", 200, 5*time.Millisecond)

	longDetail := "  <b>" + strings.Repeat("x", httpx.TelemetryMaxJSErrorLen+20) + "&</b>  "
	rawEvents := `[
		null,
		{"kind":"js_error","view":"for-you","detail":` + func() string { b, _ := json.Marshal(longDetail); return string(b) }() + `,"nested":{"z":1,"a":"<tag>&"},"lineno":42},
		{"kind":"js_error","detail":null,"message":12},
		{"genre":"appel_lent","vue":"reseau","path":"/api/v3/ui/overview?a=1&b=2","dureeMs":512.5,"status":200}
	]`

	var oldEvents []map[string]any
	if err := json.Unmarshal([]byte(rawEvents), &oldEvents); err != nil {
		t.Fatalf("unmarshal old events: %v", err)
	}
	var newEvents []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rawEvents), &newEvents); err != nil {
		t.Fatalf("unmarshal new events: %v", err)
	}

	gotCount := c.RecordFront(newEvents, now)
	if gotCount != 3 {
		t.Fatalf("RecordFront = %d, want 3", gotCount)
	}

	// Build the former Snapshot output on the same inputs.
	ts := now.UTC().Format(time.RFC3339Nano)
	oldRecents := make([]map[string]any, 0, 3)
	for _, ev := range oldEvents {
		if ev == nil {
			continue
		}
		kind, _ := ev["kind"].(string)
		if kind == "" {
			kind, _ = ev["genre"].(string)
		}
		entry := make(map[string]any, len(ev)+1)
		for k, v := range ev {
			if (kind == "js_error" || kind == "js_unhandled_rejection") && (k == "detail" || k == "details" || k == "message") {
				if s, ok := v.(string); ok {
					entry[k] = httpx.TruncateRunes(strings.TrimSpace(s), httpx.TelemetryMaxJSErrorLen)
					continue
				}
			}
			entry[k] = v
		}
		entry["received_at"] = ts
		oldRecents = append(oldRecents, entry)
	}

	beforePopulated := map[string]any{
		"server_time": now.UTC().Format(time.RFC3339Nano),
		"uptime_s":    12.5,
		"journal":     "",
		"thresholds":  map[string]any{},
		"system":      map[string]any{},
		"back": map[string]any{
			"total_requests": int64(3),
			"total_errors":   int64(1),
			"routes": []map[string]any{
				{
					"route":  "GET /api/v3/threads",
					"count":  int64(2),
					"errors": int64(1),
					"avg_ms": 30.0,
					"p50_ms": 15.0,
					"p95_ms": 45.0,
					"max_ms": 45.0,
				},
				{
					"route":  "POST /api/v3/ui/logins/{login_id}/seen",
					"count":  int64(1),
					"errors": int64(0),
					"avg_ms": 5.0,
					"p50_ms": 5.0,
					"p95_ms": 5.0,
					"max_ms": 5.0,
				},
			},
		},
		"front_server": map[string]any{
			"total_events": int64(3),
			"by_kind_view": []map[string]any{
				{"kind": "appel_lent", "view": "reseau", "count": int64(1)},
				{"kind": "js_error", "view": "for-you", "count": int64(1)},
				{"kind": "js_error", "view": "unknown", "count": int64(1)},
			},
			"recents": oldRecents,
		},
	}
	assertTelemetrySameWire(t, "populated snapshot", beforePopulated, c.Snapshot(now))

	resetAt := now.Add(5 * time.Second)
	beforeReset := map[string]any{
		"server_time": resetAt.UTC().Format(time.RFC3339Nano),
		"uptime_s":    0.0,
		"journal":     "",
		"thresholds":  map[string]any{},
		"system":      map[string]any{},
		"back": map[string]any{
			"total_requests": int64(0),
			"total_errors":   int64(0),
			"routes":         []map[string]any{},
		},
		"front_server": map[string]any{
			"total_events": int64(0),
			"by_kind_view": []map[string]any{},
			"recents":      []map[string]any{},
		},
	}
	assertTelemetrySameWire(t, "reset snapshot", beforeReset, c.Reset(resetAt))
}

func TestUILoginsWireUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 19, 9, 30, 0, 456, time.UTC)
	seenAt := at.Add(10 * time.Minute)

	beforeItems := []map[string]any{
		{
			"id":           int64(1),
			"at":           at.UTC().Format(time.RFC3339Nano),
			"ok":           true,
			"login":        httpx.TextOrNil("alice"),
			"display_name": httpx.TextOrNil("Alice <Admin & Ops>"),
			"ip":           "203.0.113.10",
			"origin":       "https://odea.example",
			"browser":      "Firefox",
			"new_ip":       false,
			"method":       "passkey",
			"seen_at":      httpx.TimeTextOrNil(&seenAt),
		},
		{
			"id":           int64(2),
			"at":           at.UTC().Format(time.RFC3339Nano),
			"ok":           false,
			"login":        httpx.TextOrNil(""),
			"display_name": httpx.TextOrNil(""),
			"ip":           "203.0.113.11",
			"origin":       "",
			"browser":      "",
			"new_ip":       true,
			"method":       "password",
			"seen_at":      httpx.TimeTextOrNil(nil),
		},
	}
	afterItems := []loginItem{
		{
			ID:          1,
			At:          at.UTC().Format(time.RFC3339Nano),
			OK:          true,
			Login:       httpx.TextOrNil("alice"),
			DisplayName: httpx.TextOrNil("Alice <Admin & Ops>"),
			IP:          "203.0.113.10",
			Origin:      "https://odea.example",
			Browser:     "Firefox",
			NewIP:       false,
			Method:      "passkey",
			SeenAt:      httpx.TimeTextOrNil(&seenAt),
		},
		{
			ID:          2,
			At:          at.UTC().Format(time.RFC3339Nano),
			OK:          false,
			Login:       httpx.TextOrNil(""),
			DisplayName: httpx.TextOrNil(""),
			IP:          "203.0.113.11",
			Origin:      "",
			Browser:     "",
			NewIP:       true,
			Method:      "password",
			SeenAt:      httpx.TimeTextOrNil(nil),
		},
	}

	assertTelemetrySameWire(t, "logins populated",
		map[string]any{"items": beforeItems, "all": true},
		loginsResponse{Items: afterItems, All: true},
	)
	assertTelemetrySameWire(t, "logins empty",
		map[string]any{"items": make([]map[string]any, 0), "all": false},
		loginsResponse{Items: make([]loginItem, 0), All: false},
	)
	assertTelemetrySameWire(t, "login seen",
		map[string]any{"ok": true, "id": int64(42)},
		loginSeenResponse{OK: true, ID: 42},
	)
}

func TestUILoginsRefusesUnknownScope(t *testing.T) {
	t.Parallel()
	handler := NewHandler(Deps{Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))})
	req := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/ui/logins?scope=all", nil),
		domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	rec := httptest.NewRecorder()
	handler.handleUILogins(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_field") {
		t.Fatalf("scope=all: got %d %s, want 400 invalid_field", rec.Code, rec.Body.String())
	}
}

func TestUIReconnectsWireUnchanged(t *testing.T) {
	t.Parallel()
	createdAt := time.Date(2026, 12, 19, 8, 0, 0, 789, time.UTC)
	expiresAt := createdAt.Add(15 * time.Minute)
	machineID := int64(7)
	urlStr := "https://auth.example/login?a=1&b=<x>"
	codeStr := "ABCD-1234"
	msgStr := "Check <browser> & paste code"

	beforeItems := []map[string]any{
		{
			"id":            "rec-1",
			"machine_id":    &machineID,
			"tool":          "claude",
			"step":          "awaiting_code",
			"url":           httpx.DerefStrPtr(&urlStr),
			"user_code":     httpx.DerefStrPtr(&codeStr),
			"awaiting_code": true,
			"message":       httpx.DerefStrPtr(&msgStr),
			"created_at":    createdAt.UTC().Format(time.RFC3339Nano),
			"expires_at":    expiresAt.UTC().Format(time.RFC3339Nano),
		},
		{
			"id":            "rec-2",
			"machine_id":    (*int64)(nil),
			"tool":          "codex",
			"step":          "pending",
			"url":           httpx.DerefStrPtr(nil),
			"user_code":     httpx.DerefStrPtr(nil),
			"awaiting_code": false,
			"message":       httpx.DerefStrPtr(nil),
			"created_at":    createdAt.UTC().Format(time.RFC3339Nano),
			"expires_at":    expiresAt.UTC().Format(time.RFC3339Nano),
		},
	}
	afterItems := []reconnectItem{
		{
			ID:           "rec-1",
			MachineID:    &machineID,
			Tool:         "claude",
			Step:         "awaiting_code",
			URL:          httpx.DerefStrPtr(&urlStr),
			UserCode:     httpx.DerefStrPtr(&codeStr),
			AwaitingCode: true,
			Message:      httpx.DerefStrPtr(&msgStr),
			CreatedAt:    createdAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:    expiresAt.UTC().Format(time.RFC3339Nano),
		},
		{
			ID:           "rec-2",
			MachineID:    nil,
			Tool:         "codex",
			Step:         "pending",
			URL:          httpx.DerefStrPtr(nil),
			UserCode:     httpx.DerefStrPtr(nil),
			AwaitingCode: false,
			Message:      httpx.DerefStrPtr(nil),
			CreatedAt:    createdAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:    expiresAt.UTC().Format(time.RFC3339Nano),
		},
	}

	assertTelemetrySameWire(t, "reconnects populated",
		map[string]any{"items": beforeItems, "count": len(beforeItems)},
		reconnectsResponse{Items: afterItems, Count: len(afterItems)},
	)
	assertTelemetrySameWire(t, "reconnects empty",
		map[string]any{"items": make([]map[string]any, 0), "count": 0},
		reconnectsResponse{Items: make([]reconnectItem, 0), Count: 0},
	)
}

func TestRecordFrontAcceptsNetworkKindsAndRefusesUnknownValues(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	collector := httpx.NewUITelemetryCollector(now)

	raw := `[
		{"kind":"network_open","view":"reseau","step":"first_image","duree_ms":142.5},
		{"kind":"network_open_stalled","view":"reseau","step":"data_received","duree_ms":5000},
		{"kind":"webgl_context_lost","view":"reseau","cible":"webgl"},
		{"kind":"webgl_context_restored","view":"reseau","cible":"webgl"},
		{"kind":"unknown_kind","view":"reseau"},
		{"kind":"network_open","view":"reseau"},
		{"kind":"network_open","view":"reseau","step":"unknown_step"},
		{"kind":"network_open_stalled","view":"reseau","step":"bad_step"},
		{"kind":"js_error","view":"reseau","step":"bad_step"}
	]`
	var events []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		t.Fatalf("unmarshal events: %v", err)
	}

	got := collector.RecordFront(events, now)
	if got != 4 {
		t.Fatalf("RecordFront = %d, want 4", got)
	}
	snap := collector.Snapshot(now)
	if snap.FrontServer.TotalEvents != 4 {
		t.Fatalf("TotalEvents = %d, want 4", snap.FrontServer.TotalEvents)
	}
}

func TestTelemetryPostAcceptsNetworkRedrawOnlyWithAKnownStep(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 18, 0, 0, 0, time.UTC)
	handler := NewHandler(Deps{Telemetry: httpx.NewUITelemetryCollector(now), Clock: ports.NewFakeClock(now)})
	body := `{"events":[
		{"kind":"network_redraw","view":"reseau","step":"graph_rebuild","duree_ms":12.5},
		{"kind":"network_redraw","view":"reseau"},
		{"kind":"network_redraw","view":"reseau","step":"unknown_step"}
	]}`
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/telemetry", strings.NewReader(body)).
		WithContext(context.WithValue(context.Background(), httpx.ActorContextKey{}, actor))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Odea-Interface", "1")
	rec := httptest.NewRecorder()

	handler.HandleUITelemetry(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 body=%s", rec.Code, rec.Body.String())
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"accepted":1}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}
