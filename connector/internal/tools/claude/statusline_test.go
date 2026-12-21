package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/hooks"
)

type recordingShimService struct {
	signals []string
	payload contract.Signal
	timeout time.Duration
}

func (r *recordingShimService) Send(command string, sig contract.Signal, timeout time.Duration, _ bool) map[string]any {
	r.signals = append(r.signals, command)
	r.payload = sig
	r.timeout = timeout
	return map[string]any{"code": "ok"}
}

func (r *recordingShimService) Unsubscribed(string) bool { return false }

func (r *recordingShimService) Log(string) {}

func TestStatusLineRateLimitsParsingAndFreshness(t *testing.T) {
	c := claudeBench(t, nil)
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	if got := c.ReadSessionQuotas(); got != nil {
		t.Fatalf("expected nil before any statusLine report, got %+v", got)
	}

	reset5h := now.Add(10 * time.Minute).Unix()
	resetWeek := now.Add(48 * time.Hour).Unix()
	c.RecordRateLimits(json.RawMessage(fmt.Sprintf(
		`{"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":%d},"seven_day":{"used_percentage":105.0,"resets_at":%d}}}`,
		reset5h, resetWeek,
	)), now)

	got := c.ReadSessionQuotas()
	if got == nil || len(got.Windows) != 2 {
		t.Fatalf("expected 2 windows, got %+v", got)
	}
	if got.Reliability != contract.Observed {
		t.Fatalf("Reliability = %q, want %q", got.Reliability, contract.Observed)
	}
	if got.Windows[0].Window != "5h" || got.Windows[0].Utilization != 23.5 || got.Windows[0].ResetAt != time.Unix(reset5h, 0).UTC().Format(time.RFC3339) {
		t.Fatalf("5h window mismatch: %+v", got.Windows[0])
	}
	if got.Windows[1].Window != "week" || got.Windows[1].Utilization != 100 {
		t.Fatalf("week window mismatch (clamped to 100): %+v", got.Windows[1])
	}

	// Expired reset_at is skipped while the other window remains.
	now = time.Unix(reset5h, 0).UTC()
	got = c.ReadSessionQuotas()
	if got == nil || len(got.Windows) != 1 || got.Windows[0].Window != "week" {
		t.Fatalf("expected only week window after 5h reset, got %+v", got)
	}

	// Stale beyond RateLimitFreshness returns nil.
	now = now.Add(RateLimitFreshness + time.Second)
	if stale := c.ReadSessionQuotas(); stale != nil {
		t.Fatalf("expected nil when snapshot is stale, got %+v", stale)
	}
}

func TestShimStatusLineSendsSignalOnlyWithRateLimits(t *testing.T) {
	c := claudeBench(t, nil)
	svc := &recordingShimService{}
	if code := c.shimStatusLine(claudeHookInput{Present: true, SessionID: "s1"}, svc); code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if len(svc.signals) != 0 {
		t.Fatalf("expected no signal without rate_limits, got %v", svc.signals)
	}

	if code := c.shimStatusLine(claudeHookInput{
		Present:    true,
		RateLimits: json.RawMessage(`{"five_hour":{"used_percentage":12.0}}`),
	}, svc); code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if len(svc.signals) != 1 || svc.signals[0] != contract.SignalRateLimits {
		t.Fatalf("expected %q signal, got %v", contract.SignalRateLimits, svc.signals)
	}
	wantRL := `{"five_hour":{"used_percentage":12.0}}`
	if string(svc.payload.RateLimits) != wantRL {
		t.Fatalf("RateLimits = %s, want %s", svc.payload.RateLimits, wantRL)
	}
	if gotView, ok := svc.payload.View()["rate_limits"].(json.RawMessage); !ok || string(gotView) != wantRL {
		t.Fatalf("View()[rate_limits] = %#v, want %s", svc.payload.View()["rate_limits"], wantRL)
	}
	if svc.timeout != statusLineSignalTimeout || svc.timeout > 300*time.Millisecond {
		t.Fatalf("expected short non-blocking statusLine timeout (%v), got %v", statusLineSignalTimeout, svc.timeout)
	}

	snaps := ParseStatusLineRateLimits(json.RawMessage(`{"five_hour":{"used_percentage":12.0,"resets_at":true}}`))
	if len(snaps) != 1 || snaps[0].resetsAt != nil {
		t.Fatalf("expected boolean resets_at to be ignored, got %+v", snaps)
	}
}

func TestCatalogModelsStoredLoginDisabled(t *testing.T) {
	c := claudeBench(t, nil)
	calls := 0
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		calls++
		return []contract.CatalogModel{{ID: "claude-opus-5-5"}}, nil
	}

	// Off: zero calls to readAPIModels, static fallback returned.
	c.SetStoredLoginQuota(false)
	got := c.CatalogModels()
	if calls != 0 {
		t.Fatalf("expected 0 API model calls when disabled, got %d", calls)
	}
	if len(got) != len(staticModels) {
		t.Fatalf("expected static fallback (%d), got %d", len(staticModels), len(got))
	}

	// On (default): readAPIModels is called.
	c.SetStoredLoginQuota(true)
	gotOn := c.CatalogModels()
	if calls != 1 || len(gotOn) != 1 || gotOn[0].ID != "claude-opus-5-5" {
		t.Fatalf("expected API model call when enabled: calls=%d got=%+v", calls, gotOn)
	}
}

func TestSyncStatusLineRespectsForeignCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"model": "opus"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ours := "/home/alice/.odea/bin/odea shim claude statusline"
	if !hooks.IsOurs(ours) {
		t.Fatalf("expected hooks.IsOurs(%q) to be true", ours)
	}

	if err := syncStatusLine(path, ours, ""); err != nil {
		t.Fatal(err)
	}
	if statusLineNeedsInstall(path, ours) {
		t.Fatal("statusLine should be reported as installed")
	}
	if !statusLineNeedsRemoval(path) {
		t.Fatal("statusLineNeedsRemoval should be true when our statusLine is present")
	}

	// Removing our statusLine removes it cleanly.
	if err := syncStatusLine(path, "", ""); err != nil {
		t.Fatal(err)
	}
	if statusLineNeedsRemoval(path) {
		t.Fatal("statusLineNeedsRemoval should be false after removal")
	}
	raw, _ := os.ReadFile(path)
	var doc struct {
		StatusLine json.RawMessage `json:"statusLine"`
	}
	_ = json.Unmarshal(raw, &doc)
	if len(doc.StatusLine) > 0 && string(doc.StatusLine) != "null" {
		t.Fatalf("expected statusLine removed, got %s", string(raw))
	}

	// Foreign statusLine is never overwritten or removed.
	foreign := `{"model": "opus", "statusLine": {"type": "command", "command": "custom-statusline"}}` + "\n"
	if err := os.WriteFile(path, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	if statusLineNeedsRemoval(path) {
		t.Fatal("statusLineNeedsRemoval must be false for a foreign statusLine")
	}
	if err := syncStatusLine(path, ours, ""); err != nil {
		t.Fatal(err)
	}
	if err := syncStatusLine(path, "", ""); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != foreign {
		t.Fatalf("foreign statusLine modified: %s", string(after))
	}
}
