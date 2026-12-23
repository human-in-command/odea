package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAutoHandoffBreakerTripped(t *testing.T) {
	for name, tc := range map[string]struct {
		abandonedAuto int
		want          bool
	}{
		"no abandonment":       {0, false},
		"one abandonment":      {1, false},
		"max abandonments":     {AutoHandoffMaxAbandons, true},
		"beyond the threshold": {7, true},
	} {
		if got := AutoHandoffBreakerTripped(tc.abandonedAuto); got != tc.want {
			t.Errorf("%s: tripped = %v, want %v", name, got, tc.want)
		}
	}
}

func TestHandoffLineAutoSuspended(t *testing.T) {
	line := HandoffLineAutoSuspended("agent@machine#c1", 3)
	for _, want := range []string{"agent@machine#c1", "3 failed attempts"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q misses %q", line, want)
		}
	}
	if strings.Contains(line, "re-enable") {
		t.Errorf("line %q must not promise a re-enable action", line)
	}
}

func TestLaunchActionDeclaredSession(t *testing.T) {
	for name, tc := range map[string]struct {
		result []byte
		want   string
	}{
		"numeric identifier": {[]byte(`{"session_id": 4242}`), "4242"},
		"textual identifier": {[]byte(`{"session_id": "4242"}`), "4242"},
		"padded text":        {[]byte(`{"session_id": " 4242 "}`), "4242"},
		"blank text":         {[]byte(`{"session_id": "  "}`), ""},
		"null value":         {[]byte(`{"session_id": null}`), ""},
		"absent key":         {[]byte(`{"job": "bg-1"}`), ""},
		"non-object result":  {[]byte(`["4242"]`), ""},
		"invalid JSON":       {[]byte(`{"session_id": `), ""},
		"empty result":       {nil, ""},
		"unrelated datatype": {[]byte(`{"session_id": true}`), ""},
	} {
		if got := LaunchActionDeclaredSession(tc.result); got != tc.want {
			t.Errorf("%s: declared session = %q, want %q", name, got, tc.want)
		}
	}
}

func TestLaunchCompletedWithoutSession(t *testing.T) {
	for name, tc := range map[string]struct {
		state  string
		result []byte
		want   bool
	}{
		"done without a session":   {ActionStateDone, []byte(`{}`), true},
		"done with a session":      {ActionStateDone, []byte(`{"session_id": 8}`), false},
		"failed without a session": {ActionStateFailed, []byte(`{}`), false},
		"in progress":              {ActionStateInProgress, []byte(`{}`), false},
	} {
		if got := LaunchCompletedWithoutSession(tc.state, tc.result); got != tc.want {
			t.Errorf("%s: completed without session = %v, want %v", name, got, tc.want)
		}
	}
}

func TestBuildAutoHandoffBreakerIncident(t *testing.T) {
	ownerID := int64(42)
	now := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	inc := BuildAutoHandoffBreakerIncident(
		77,
		&ownerID,
		"workstation",
		"dev-agent",
		"ab12c",
		"gemini",
		"dev-agent@workstation#ab12c (worker)",
		2,
		now,
	)

	if inc.Kind != IncidentKindAutoHandoffSuspended {
		t.Fatalf("Kind = %q, want %q", inc.Kind, IncidentKindAutoHandoffSuspended)
	}
	if NormalizeIncidentKind(string(inc.Kind)) != IncidentKindAutoHandoffSuspended {
		t.Fatalf("NormalizeIncidentKind(%q) = %q, want %q", inc.Kind, NormalizeIncidentKind(string(inc.Kind)), IncidentKindAutoHandoffSuspended)
	}
	if inc.Severity != IncidentSeverityError {
		t.Fatalf("Severity = %q, want %q", inc.Severity, IncidentSeverityError)
	}
	if inc.OwnerUserID == nil || *inc.OwnerUserID != ownerID {
		t.Fatalf("OwnerUserID = %v, want %d", inc.OwnerUserID, ownerID)
	}
	if inc.Machine != "workstation" || inc.Agent != "dev-agent" || inc.SessionCode != "ab12c" || inc.Tool != "gemini" {
		t.Fatalf("unexpected identity fields: %+v", inc)
	}
	if !strings.Contains(inc.Message, "dev-agent@workstation#ab12c (worker)") || !strings.Contains(inc.Message, "2 failed attempts") {
		t.Fatalf("Message = %q, missing label or count", inc.Message)
	}
	if !inc.OccurredAt.Equal(now) || !inc.CreatedAt.Equal(now) {
		t.Fatalf("timestamps = (%v, %v), want %v", inc.OccurredAt, inc.CreatedAt, now)
	}

	var details struct {
		Reason        string `json:"reason"`
		SessionID     int64  `json:"session_id"`
		SessionCode   string `json:"session_code"`
		AbandonedAuto int    `json:"abandoned_auto"`
	}
	if err := json.Unmarshal(inc.Details, &details); err != nil {
		t.Fatalf("unmarshal details: %v", err)
	}
	if details.Reason != AutoHandoffBreakerIncidentReason {
		t.Fatalf("details.reason = %q, want %q", details.Reason, AutoHandoffBreakerIncidentReason)
	}
	if details.SessionID != 77 || details.SessionCode != "ab12c" || details.AbandonedAuto != 2 {
		t.Fatalf("unexpected details metadata: %+v", details)
	}
	if strings.Contains(string(inc.Details), `"action"`) {
		t.Fatalf("details %s must carry no re-enable action", inc.Details)
	}
}

// TestHandoffAlertThreads verifies the suspension alert goes to the origin
// thread and falls back to the whole list of open threads when the origin
// cannot be resolved to an open thread.
func TestHandoffAlertThreads(t *testing.T) {
	cases := []struct {
		name           string
		openThreads    []int64
		originThreadID int64
		want           []int64
	}{
		{"origin in open", []int64{10, 20, 30}, 20, []int64{20}},
		{"origin first", []int64{10, 20, 30}, 10, []int64{10}},
		{"origin last", []int64{10, 20, 30}, 30, []int64{30}},
		{"origin not in open", []int64{10, 20, 30}, 40, []int64{10, 20, 30}},
		{"no origin", []int64{10, 20, 30}, 0, []int64{10, 20, 30}},
		{"negative origin", []int64{10, 20, 30}, -5, []int64{10, 20, 30}},
		{"empty open", []int64{}, 10, nil},
		{"empty open no origin", []int64{}, 0, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := HandoffAlertThreads(c.openThreads, c.originThreadID)
			if !slices.Equal(got, c.want) {
				t.Errorf("HandoffAlertThreads(%v, %d) = %v, want %v", c.openThreads, c.originThreadID, got, c.want)
			}
		})
	}
}

func TestAutoHandoffBreakerLabel(t *testing.T) {
	role, empty := "Builder", ""
	if got := AutoHandoffBreakerLabel("dev", "devbox", "ab12c", &role); got != "dev@devbox#ab12c (Builder)" {
		t.Errorf("with a role = %q", got)
	}
	if got := AutoHandoffBreakerLabel("dev", "devbox", "ab12c", &empty); got != "dev@devbox#ab12c" {
		t.Errorf("without a role = %q", got)
	}
}
