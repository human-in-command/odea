package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func TestValidateThreadSubject(t *testing.T) {
	got, err := ValidateThreadSubject("  Messaging slice  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Messaging slice" {
		t.Fatalf("got %q, want %q", got, "Messaging slice")
	}

	if _, err := ValidateThreadSubject("ab"); err == nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("short subject: err = %v, want ErrInvalidInput", err)
	}
	if _, err := ValidateThreadSubject(strings.Repeat("x", 201)); err == nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("long subject: err = %v, want ErrInvalidInput", err)
	}
}

func TestValidateRequestTransition(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	pending := RequestStatus{ID: 1, MessageID: 10, AgentID: 2}
	inProgress := RequestStatus{ID: 1, MessageID: 10, AgentID: 2, StartedAt: &now}
	done := RequestStatus{ID: 1, MessageID: 10, AgentID: 2, StartedAt: &now, DoneAt: &now, Result: "ok"}

	eta := 15
	st, res, err := ValidateRequestTransition(pending, "in_progress", "", &eta)
	if err != nil || st != RequestStateInProgress || res != "" {
		t.Fatalf("pending -> in_progress: got (%q, %q, %v)", st, res, err)
	}

	st, res, err = ValidateRequestTransition(inProgress, "done", "  verified  ", nil)
	if err != nil || st != RequestStateDone || res != "verified" {
		t.Fatalf("in_progress -> done: got (%q, %q, %v)", st, res, err)
	}

	// Done without result must fail.
	if _, _, err := ValidateRequestTransition(inProgress, "done", "   ", nil); err == nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("done without result: err = %v, want ErrInvalidInput", err)
	}

	// Transition from done must return CodeAlreadyDone.
	if _, _, err := ValidateRequestTransition(done, "in_progress", "", nil); err == nil || err.Code != apiv3.CodeAlreadyDone {
		t.Fatalf("done -> in_progress: err = %v, want CodeAlreadyDone", err)
	}

	closedWithoutAnswer := RequestStatus{
		ID: 1, MessageID: 10, AgentID: 2,
		ClosedAt: &now, ClosedCause: RequestClosedCauseLeftThread,
	}
	if _, _, err := ValidateRequestTransition(closedWithoutAnswer, "in_progress", "", nil); err == nil || err.Code != apiv3.CodeAlreadyDone {
		t.Fatalf("closed_without_answer -> in_progress: err = %v, want CodeAlreadyDone", err)
	}
	if got := closedWithoutAnswer.State(); got != RequestStateClosedWithoutAnswer {
		t.Fatalf("closedWithoutAnswer.State() = %q, want %q", got, RequestStateClosedWithoutAnswer)
	}
	if closedWithoutAnswer.IsOpen() {
		t.Fatal("closedWithoutAnswer.IsOpen() = true, want false")
	}
	if !pending.IsOpen() || !inProgress.IsOpen() || done.IsOpen() {
		t.Fatalf("IsOpen() mismatch: pending=%v inProgress=%v done=%v", pending.IsOpen(), inProgress.IsOpen(), done.IsOpen())
	}

	// Invalid target state.
	if _, _, err := ValidateRequestTransition(pending, "cancelled", "", nil); err == nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid state: err = %v, want ErrInvalidInput", err)
	}

	// Non-positive ETA.
	zero := 0
	if _, _, err := ValidateRequestTransition(pending, "in_progress", "", &zero); err == nil || !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero eta: err = %v, want ErrInvalidInput", err)
	}
}

func TestRequestClosedCauses(t *testing.T) {
	causes := AllRequestClosedCauses()
	if len(causes) != 3 {
		t.Fatalf("len(AllRequestClosedCauses()) = %d, want 3", len(causes))
	}
	for _, c := range causes {
		if !c.Valid() {
			t.Fatalf("%q.Valid() = false, want true", c)
		}
	}
	for _, bad := range []RequestClosedCause{"", "other"} {
		if bad.Valid() {
			t.Fatalf("%q.Valid() = true, want false", bad)
		}
	}
}

func TestValidateThreadCloseAndReopen(t *testing.T) {
	openThread := Thread{ID: 1, State: ThreadStateOpen}
	closedThread := Thread{ID: 1, State: ThreadStateClosed}
	archivedThread := Thread{ID: 1, State: ThreadStateArchived}

	// Pending requests without confirm -> 409 PreFlightRequired.
	if _, err := ValidateThreadClose(ThreadStateFromAPI, openThread, "Done", false, 2); err == nil || err.Code != apiv3.CodePendingRequests {
		t.Fatalf("pending without confirm: err = %v, want CodePendingRequests", err)
	}
	// Pending requests with confirm -> allowed.
	if got, err := ValidateThreadClose(ThreadStateFromAPI, openThread, "Done", true, 2); err != nil || got != "Done" {
		t.Fatalf("pending with confirm: got (%q, %v)", got, err)
	}
	// Already closed.
	if _, err := ValidateThreadClose(ThreadStateFromAPI, closedThread, "Done", true, 0); err == nil || err.Code != apiv3.CodeAlreadyClosed {
		t.Fatalf("already closed: err = %v, want CodeAlreadyClosed", err)
	}
	// Archived cannot close or reopen.
	if _, err := ValidateThreadClose(ThreadStateFromAPI, archivedThread, "Done", true, 0); err == nil || err.Code != apiv3.CodeThreadArchived {
		t.Fatalf("archived close: err = %v, want CodeThreadArchived", err)
	}
	if _, err := ValidateThreadReopen(ThreadStateFromAPI, archivedThread, "Again"); err == nil || err.Code != apiv3.CodeThreadArchived {
		t.Fatalf("archived reopen: err = %v, want CodeThreadArchived", err)
	}
	// Reopen open thread -> CodeAlreadyOpen.
	if _, err := ValidateThreadReopen(ThreadStateFromAPI, openThread, "Again"); err == nil || err.Code != apiv3.CodeAlreadyOpen {
		t.Fatalf("reopen open: err = %v, want CodeAlreadyOpen", err)
	}
	// Reopen closed thread -> ok.
	if got, err := ValidateThreadReopen(ThreadStateFromAPI, closedThread, "  Follow-up  "); err != nil || got != "Follow-up" {
		t.Fatalf("reopen closed: got (%q, %v)", got, err)
	}
}

func TestValidateLeaveThreadRequests(t *testing.T) {
	if ref := ValidateLeaveThreadRequests(42, nil, false); ref != nil {
		t.Fatalf("empty open requests: got %+v, want nil", ref)
	}
	ref := ValidateLeaveThreadRequests(42, []int64{101, 102}, false)
	if ref == nil {
		t.Fatal("open requests without confirm: got nil, want 409 Refusal")
	}
	if ref.Status != 409 || ref.Code != apiv3.CodePendingRequests {
		t.Fatalf("refusal = (%d, %q), want (409, %q)", ref.Status, ref.Code, apiv3.CodePendingRequests)
	}
	if !strings.Contains(ref.Why, "101, 102") || !strings.Contains(ref.WhatToDo, "--confirm") {
		t.Fatalf("refusal text = (Why=%q, WhatToDo=%q), want IDs and --confirm", ref.Why, ref.WhatToDo)
	}
	if ref := ValidateLeaveThreadRequests(42, []int64{101, 102}, true); ref != nil {
		t.Fatalf("open requests with confirm: got %+v, want nil", ref)
	}
}

func TestRefuseLostThreadTransition(t *testing.T) {
	cases := []struct {
		name       string
		current    string
		target     string
		wantCode   apiv3.RefusalCode
		wantStatus int
	}{
		// A close lost to a concurrent close or archive.
		{"close on closed", ThreadStateClosed, ThreadStateClosed, apiv3.CodeAlreadyClosed, 409},
		{"close on archived", ThreadStateArchived, ThreadStateClosed, apiv3.CodeThreadArchived, 409},
		// A reopen lost to a concurrent reopen or archive.
		{"reopen on open", ThreadStateOpen, ThreadStateOpen, apiv3.CodeAlreadyOpen, 409},
		{"reopen on archived", ThreadStateArchived, ThreadStateOpen, apiv3.CodeThreadArchived, 409},
		// Unknown targets still refuse instead of returning nil.
		{"unknown target", ThreadStateOpen, "merged", apiv3.CodeThreadClosed, 409},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref := RefuseLostThreadTransition(tc.current, tc.target)
			if ref == nil {
				t.Fatalf("lost transition (%s -> %s): refusal is nil", tc.current, tc.target)
			}
			if ref.Code != tc.wantCode {
				t.Fatalf("lost transition (%s -> %s): code = %s, want %s", tc.current, tc.target, ref.Code, tc.wantCode)
			}
			if ref.Status != tc.wantStatus {
				t.Fatalf("lost transition (%s -> %s): status = %d, want %d", tc.current, tc.target, ref.Status, tc.wantStatus)
			}
		})
	}
}

func TestParseAgentTarget(t *testing.T) {
	target, err := ParseAgentTarget("bob@host-1#ab12c")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if target.AgentName != "bob" || target.MachineName != "host-1" || target.SessionCode != "ab12c" {
		t.Fatalf("unexpected target: %+v", target)
	}

	target2, err := ParseAgentTarget("alice@host-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if target2.AgentName != "alice" || target2.MachineName != "host-1" || target2.SessionCode != "" {
		t.Fatalf("unexpected target2: %+v", target2)
	}

	target3, err := ParseAgentTarget("#ZX98Y")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if target3.SessionCode != "zx98y" {
		t.Fatalf("unexpected target3: %+v", target3)
	}

	if _, err := ParseAgentTarget("invalid-no-at"); err == nil || err.Code != apiv3.CodeUnreadableAddress {
		t.Fatalf("invalid address: err = %v, want CodeUnreadableAddress", err)
	}
}

func TestParseWakeupSchedule(t *testing.T) {
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)

	first, interval, ends, err := ParseWakeupSchedule("30m", "", "", "", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantFirst := now.Add(30 * time.Minute)
	if !first.Equal(wantFirst) || !ends.Equal(wantFirst) || interval != nil {
		t.Fatalf("got (%v, %v, %v), want (%v, nil, %v)", first, interval, ends, wantFirst, wantFirst)
	}

	first, interval, ends, err = ParseWakeupSchedule("1d", "", "2h", "3d", now)
	if err != nil {
		t.Fatalf("recurring error: %v", err)
	}
	if interval == nil || *interval != 7200 {
		t.Fatalf("interval = %v, want 7200", interval)
	}
	if !ends.Equal(now.Add(72 * time.Hour)) {
		t.Fatalf("ends = %v, want %v", ends, now.Add(72*time.Hour))
	}

	if _, _, _, err := ParseWakeupSchedule("", "", "", "", now); err == nil {
		t.Fatalf("missing schedule should fail")
	}
	if _, _, _, err := ParseWakeupSchedule("10m", "", "30s", "", now); err == nil {
		t.Fatalf("sub-minute interval should fail")
	}
	if _, _, _, err := ParseWakeupSchedule("10m", "", "5m", "", now); err == nil {
		t.Fatalf("recurring wakeup without until should fail")
	}
}

func TestTruncateRunes(t *testing.T) {
	// Multi-byte UTF-8 characters (em-dash, accented letters, emoji) must never be split.
	input := "éàü — 🚀🎉"
	if got := TruncateRunes(input, 6); got != "éàü — " {
		t.Fatalf("TruncateRunes(6) = %q, want %q", got, "éàü — ")
	}
	if got := TruncateRunes(input, 100); got != input {
		t.Fatalf("TruncateRunes(100) = %q, want %q", got, input)
	}
	if got := TruncateRunes(input, 0); got != "" {
		t.Fatalf("TruncateRunes(0) = %q, want empty", got)
	}
}

func TestParseAgentTargetSessionCodeSuffix(t *testing.T) {
	got, ref := ParseAgentTarget("worker@box#ab12c")
	if ref != nil || got.AgentName != "worker" || got.MachineName != "box" || got.SessionCode != "ab12c" {
		t.Fatalf("qualified target = %+v, ref=%v", got, ref)
	}
	got, ref = ParseAgentTarget("#AB12C")
	if ref != nil || got.SessionCode != "ab12c" || got.AgentName != "" {
		t.Fatalf("bare code target = %+v, ref=%v", got, ref)
	}
	for _, raw := range []string{"#4935", "worker@box#4935"} {
		_, ref := ParseAgentTarget(raw)
		if ref == nil || ref.Code != apiv3.CodeUnreadableAddress || !strings.Contains(ref.WhatToDo, "odea pulse") {
			t.Fatalf("ParseAgentTarget(%q) refusal = %+v", raw, ref)
		}
	}
}

func TestThreadPublishesToTeamChannel(t *testing.T) {
	t.Parallel()
	teamID := int64(7)
	if (Thread{TeamID: nil, TeamVisibility: "team"}).PublishesToTeamChannel() {
		t.Fatalf("thread without team_id must not publish to team channel")
	}
	if !(Thread{TeamID: &teamID, TeamVisibility: ""}).PublishesToTeamChannel() {
		t.Fatalf("default team_visibility must publish to team channel")
	}
	if !(Thread{TeamID: &teamID, TeamVisibility: "team"}).PublishesToTeamChannel() {
		t.Fatalf("team_visibility=team must publish to team channel")
	}
	if (Thread{TeamID: &teamID, TeamVisibility: "participants"}).PublishesToTeamChannel() {
		t.Fatalf("team_visibility=participants must not publish to team channel")
	}
}

func TestAutoCloseRequestResult(t *testing.T) {
	t.Parallel()

	if got := AutoCloseRequestResult("  Fixed **the bug**.\nMore details. ", 42); got != "Fixed the bug. More details." {
		t.Fatalf("plain/markdown result = %q", got)
	}
	if got := AutoCloseRequestResult("   \n\t  ", 99); got != "answered in #99" {
		t.Fatalf("empty fallback = %q, want %q", got, "answered in #99")
	}
	if got := AutoCloseRequestResult("```\n```", 100); got != "answered in #100" {
		t.Fatalf("code-fence-only fallback = %q, want %q", got, "answered in #100")
	}

	long := strings.Repeat("é ", 200)
	gotLong := AutoCloseRequestResult(long, 7)
	if n := utf8.RuneCountInString(gotLong); n == 0 || n > apiv3.LineMaxLen {
		t.Fatalf("truncated rune length = %d, want in (0, %d]", n, apiv3.LineMaxLen)
	}
	if !strings.HasSuffix(gotLong, "…") {
		t.Fatalf("expected ellipsis suffix on truncated result, got %q", gotLong)
	}
}
