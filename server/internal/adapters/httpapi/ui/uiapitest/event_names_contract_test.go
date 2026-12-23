package uiapitest

import (
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestNormalizeSystemEvent_GoContractPreserved(t *testing.T) {
	t.Run("handoff invited event preserves releve, ancienne, handoff_id, and trigger", func(t *testing.T) {
		raw := map[string]any{
			"by":                     "handoff",
			"handoff_id":             852,
			"predecessor":            "claude-code@host-a#old12",
			"invited":                "claude-code@host-a#new34",
			"predecessor_session_id": 100,
			"successor_session_id":   101,
			"trigger":                "auto",
			"context":                312000,
			"threshold":              300000,
		}
		ev, norm := httpx.NormalizeSystemEvent("invited", raw, "handoff: claude-code@host-a#old12 handed over to claude-code@host-a#new34", "")
		if ev != "invited" || norm == nil {
			t.Fatalf("handoff invited event was stripped: ev=%q norm=%v", ev, norm)
		}
		h, _ := norm["handoff"].(map[string]any)
		if norm["cause"] != "handoff" {
			t.Errorf("expected cause=handoff, got %v", norm["cause"])
		}
		if h["successor"] != "claude-code@host-a#new34" {
			t.Errorf("expected successor=claude-code@host-a#new34, got %v", h["successor"])
		}
		if h["predecessor"] != "claude-code@host-a#old12" {
			t.Errorf("expected predecessor=claude-code@host-a#old12, got %v", h["predecessor"])
		}
		if h["trigger"] != "auto" {
			t.Errorf("expected trigger=auto, got %v", h["trigger"])
		}
		if h["handoff_id"] != float64(852) {
			t.Errorf("expected handoff_id=852, got %v", h["handoff_id"])
		}
	})

	t.Run("handoff lifecycle stage events preserve stage, hibernated, ancienne, and handoff_id without releve", func(t *testing.T) {
		depRaw := map[string]any{
			"by":          "handoff",
			"stage":       "note_deposited",
			"hibernated":  true,
			"handoff_id":  853,
			"predecessor": "claude-code@host-a#Worker",
			"trigger":     "hibernate",
		}
		ev, norm := httpx.NormalizeSystemEvent("invited", depRaw, "handoff: claude-code@host-a#Worker deposited its handoff note (automatic warm hibernation, woken automatically by the next message)", "")
		if ev != "invited" || norm == nil {
			t.Fatalf("note_deposited event was stripped: ev=%q norm=%v", ev, norm)
		}
		h1, _ := norm["handoff"].(map[string]any)
		if norm["cause"] != "handoff" || h1["stage"] != "note_deposited" || h1["hibernated"] != true || h1["predecessor"] != "claude-code@host-a#Worker" {
			t.Errorf("unexpected note_deposited norm=%v", norm)
		}

		launchRaw := map[string]any{
			"by":          "handoff",
			"stage":       "launch_requested",
			"handoff_id":  853,
			"predecessor": "claude-code@host-a#Worker",
			"action_id":   99,
		}
		ev2, norm2 := httpx.NormalizeSystemEvent("invited", launchRaw, "handoff: successor launched for claude-code@host-a#Worker", "")
		if ev2 != "invited" || norm2 == nil {
			t.Fatalf("launch_requested event was stripped: ev=%q norm=%v", ev2, norm2)
		}
		h2, _ := norm2["handoff"].(map[string]any)
		if norm2["cause"] != "handoff" || h2["stage"] != "launch_requested" || h2["predecessor"] != "claude-code@host-a#Worker" {
			t.Errorf("unexpected launch_requested norm=%v", norm2)
		}
	})

	t.Run("credit_exhausted invited event preserves utilization and window", func(t *testing.T) {
		raw := map[string]any{
			"by":          "credit_exhausted",
			"session":     "claude-code@host-a#abc12",
			"provider":    "anthropic",
			"window":      "5h",
			"utilization": 98,
		}
		ev, norm := httpx.NormalizeSystemEvent("invited", raw, "credit exhausted", "")
		if ev != "invited" || norm == nil {
			t.Fatalf("credit_exhausted event was stripped: ev=%q norm=%v", ev, norm)
		}
		c, _ := norm["credit"].(map[string]any)
		if norm["cause"] != "credit_exhausted" || c["window"] != "5h" || c["utilization"] != float64(98) {
			t.Errorf("unexpected credit_exhausted norm=%v", norm)
		}
	})

	t.Run("zdr line keeps its fields for the interface", func(t *testing.T) {
		raw := map[string]any{"by": "zdr", "subscription": "anthropic", "label": "Claude Code", "client": false}
		ev, norm := httpx.NormalizeSystemEvent("invited", raw, "Claude Code is not ZDR", "")
		z, _ := norm["zdr"].(map[string]any)
		if ev != "invited" || norm["cause"] != "zdr" || z["label"] != "Claude Code" {
			t.Fatalf("zdr line was stripped: ev=%q norm=%v", ev, norm)
		}
	})

	t.Run("launch joined event attributes join to spawned session, not requester", func(t *testing.T) {
		raw := map[string]any{
			"by":         "launch",
			"who":        "operator@odea",
			"invited":    "claude-code@host-a#spw99",
			"action":     42,
			"session_id": 555,
		}
		ev, norm := httpx.NormalizeSystemEvent("joined", raw, "joined: session spawned by operator@odea (claude-code@host-a#spw99)", "operator@odea")
		if ev != "joined" || norm == nil {
			t.Fatalf("launch joined event was stripped: ev=%q norm=%v", ev, norm)
		}
		actor, _ := norm["actor"].(map[string]any)
		if norm["participant"] != "claude-code@host-a#spw99" {
			t.Errorf("expected participant=claude-code@host-a#spw99, got %v", norm["participant"])
		}
		if norm["cause"] != "launch" || actor["name"] != "operator@odea" {
			t.Errorf("expected cause=launch and actor operator@odea, got %v", norm)
		}
	})

	t.Run("removed session ended, muted, and unknown cause by the system", func(t *testing.T) {
		ev, norm := httpx.NormalizeSystemEvent("removed", map[string]any{
			"auto": true, "cause": "session_terminee", "par": "systeme", "retire": "a@m#C29",
		}, "a@m#C29 a quitté le fil : session terminée", "")
		if ev != "removed" || norm == nil || norm["cause"] != "session_ended" || norm["removed"] != "a@m#C29" {
			t.Fatalf("session_terminee got (%q, %#v)", ev, norm)
		}

		ev2, norm2 := httpx.NormalizeSystemEvent("removed", map[string]any{
			"cause": "sourdine", "par": "systeme", "quitte": true, "retire": "a@m#C12",
		}, "a@m#C12 a quitté le fil", "")
		if ev2 != "removed" || norm2 == nil || norm2["cause"] != "muted" || norm2["removed"] != "a@m#C12" {
			t.Fatalf("sourdine got (%q, %#v)", ev2, norm2)
		}

		ev3, norm3 := httpx.NormalizeSystemEvent("removed", map[string]any{
			"cause": "unknown_cause", "par": "systeme", "retire": "a@m#C1",
		}, "", "")
		if ev3 != "removed" || norm3 == nil || norm3["removed"] != "a@m#C1" {
			t.Fatalf("unknown cause with par=systeme got (%q, %#v)", ev3, norm3)
		}
	})
}
