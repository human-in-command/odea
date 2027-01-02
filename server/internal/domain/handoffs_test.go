package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

func TestHandoffLineRequestAndBounds(t *testing.T) {
	line := HandoffLineRequest("code", "role", "operator", 5)
	if !strings.Contains(line, "odea help handoff-note") {
		t.Fatalf("expected odea help handoff-note reference, got %q", line)
	}
	if !strings.Contains(line, "5 min") {
		t.Fatalf("expected delay in line, got %q", line)
	}
	if n := utf8.RuneCountInString(line); n > HandoffBreadcrumbMax {
		t.Fatalf("line length %d exceeds %d: %q", n, HandoffBreadcrumbMax, line)
	}

	longRequester := strings.Repeat("agent-name-", 30)
	bounded := HandoffLineRequest("code", "role", longRequester, 10)
	if n := utf8.RuneCountInString(bounded); n > HandoffBreadcrumbMax {
		t.Fatalf("bounded line length %d exceeds %d: %q", n, HandoffBreadcrumbMax, bounded)
	}
	if !strings.Contains(bounded, "odea help handoff-note") {
		t.Fatalf("bounded line lost help reference: %q", bounded)
	}

	autoLine := HandoffAutoLineRequest("code", "role", 312000, 300000, 5)
	if !strings.Contains(autoLine, "312 k") || !strings.Contains(autoLine, "300 k") || !strings.Contains(autoLine, "odea help handoff-note") {
		t.Fatalf("unexpected auto line: %q", autoLine)
	}
	if n := utf8.RuneCountInString(autoLine); n > HandoffBreadcrumbMax {
		t.Fatalf("auto line length %d exceeds %d", n, HandoffBreadcrumbMax)
	}

	longRole := strings.Repeat("Senior-Reviewer-", 150)
	roleBounded := HandoffLineRequest("code", longRole, "operator", 10)
	if n := utf8.RuneCountInString(roleBounded); n > HandoffBreadcrumbMax {
		t.Fatalf("long role line length %d exceeds %d", n, HandoffBreadcrumbMax)
	}
	if !strings.Contains(roleBounded, "odea help handoff-note") {
		t.Fatalf("long role line lost help reference: %q", roleBounded)
	}

	bothLong := HandoffLineRequest("code", longRole, longRequester, 10)
	if n := utf8.RuneCountInString(bothLong); n > HandoffBreadcrumbMax {
		t.Fatalf("long role+requester line length %d exceeds %d", n, HandoffBreadcrumbMax)
	}
	if !strings.Contains(bothLong, "odea help handoff-note") {
		t.Fatalf("long role+requester line lost help reference: %q", bothLong)
	}

	if got := HandoffLineRequest("", "", "operator", 5); !strings.HasPrefix(got, "Handoff requested by operator:") {
		t.Fatalf("empty code+role line = %q, want prefix %q", got, "Handoff requested by operator:")
	}
	if got := HandoffLineRequest("code", "", "operator", 5); !strings.HasPrefix(got, "code: handoff note requested, you write it. Handoff requested by operator:") {
		t.Fatalf("empty role line = %q", got)
	}
	if got := HandoffLineRequest("", "role", "operator", 5); !strings.HasPrefix(got, "role: handoff note requested, you write it. Handoff requested by operator:") {
		t.Fatalf("empty code line = %q", got)
	}
}

func TestHandoffMissingSectionCount(t *testing.T) {
	full := "## My role and posture\n## When and how I delegate\n## Durable instructions from the human\n"
	if got := HandoffMissingSectionCount(full); got != 0 {
		t.Fatalf("complete note missing section count = %d, want 0", got)
	}
	if got := HandoffMissingSectionCount("## My role and posture\n"); got != 2 {
		t.Fatalf("incomplete note missing section count = %d, want 2", got)
	}
}

func TestHandoffMemoryAidLines(t *testing.T) {
	if lines := HandoffMemoryAidLines(nil); len(lines) != 0 {
		t.Fatalf("expected empty memory aid for no threads, got %v", lines)
	}
	t1 := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	threads := []HandoffThreadInventory{
		{
			ID:             10,
			Subject:        "Older thread",
			LastActivityAt: &t1,
			Alone:          true,
		},
		{
			ID:                20,
			Subject:           "Active work",
			LastActivityAt:    &t2,
			StalePinnedDocIDs: []int64{12, 15},
			RequestsForMe:     []OpenRequestResume{{ID: 99, Author: "coord", State: WelcomeRequestStatePending}},
			Wakeups:           []HandoffWakeupSummary{{Number: 1, NextFire: "19:30", Text: "check CI"}},
		},
	}
	lines := HandoffMemoryAidLines(threads)
	if len(lines) == 0 {
		t.Fatal("expected non-empty memory aid lines")
	}
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > HandoffBreadcrumbMax {
			t.Fatalf("memory aid line exceeds %d runes (%d): %q", HandoffBreadcrumbMax, n, l)
		}
	}
	joined := strings.Join(lines, " ")
	idx20 := strings.Index(joined, `"Active work" (thread #20)`)
	idx10 := strings.Index(joined, `"Older thread" (thread #10)`)
	if idx20 < 0 || idx10 < 0 || idx20 > idx10 {
		t.Fatalf("expected #20 before #10 (most recent first), got: %q", joined)
	}
	if !strings.Contains(joined, "Stale pinned documents: thread 20 #12 #15. `odea doc confirm") || !strings.Contains(joined, "1 req.") || !strings.Contains(joined, "1 wake.") {
		t.Fatalf("expected summary tags in memory aid: %q", joined)
	}
}

func TestBuildSuccessorInstructionNormalAndEmergency(t *testing.T) {
	now := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	model := "gemini-4-neon"
	effort := "high"
	threads := []HandoffThreadInventory{
		{
			ID:                42,
			Subject:           "Handoff Parity",
			LastActivityAt:    &now,
			ActivityLabel:     "07/12 19:00",
			Goal:              "Ship full handoff parity",
			Participants:      []string{"coord@host"},
			RequestsForMe:     []OpenRequestResume{{ID: 501, Author: "coord@host", State: WelcomeRequestStatePending}},
			RequestsFromMe:    []HandoffRequestSummary{{ID: 502, WaitingOn: []string{"worker@host"}}},
			Wakeups:           []HandoffWakeupSummary{{Number: 1, NextFire: "20:00", Cadence: "every 30m", Text: "check tests"}},
			StalePinnedDocIDs: []int64{7},
			ActiveDocs:        []HandoffDocSummary{{ID: 8, Kind: "note", Title: "Scratchpad"}},
		},
		{
			ID:             43,
			Subject:        "Private scratch",
			LastActivityAt: &now,
			Alone:          true,
		},
	}
	normal := BuildSuccessorInstruction(HandoffInstructionInput{
		Requester:      "coord@host",
		OldSession:     "dev@host#abcde",
		HandoffNote:    "## My role and posture\nDev.\n## In progress\nTests.",
		Threads:        threads,
		Choice:         &HandoffChoice{Tool: "gemini", Model: &model, Reasoning: &effort},
		Launched:       []HandoffLaunchedSession{{ActionID: 77, Role: "sub-worker"}},
		FallbackCredit: false,
	})
	for _, want := range []string{
		"Handoff brief from dev@host#abcde, requested by coord@host:",
		`#77 "sub-worker"`,
		"Chosen for you at handoff: tool gemini, model gemini-4-neon, effort high.",
		"post one short sentence in #42, and only there",
		"It was alone in some threads (#43).",
		"## Fetch your context from Odea",
		"Before working in a thread: `odea recall <thread>`",
		"`odea read <thread> -n <count>`",
		"Handoff note:",
	} {
		if !strings.Contains(normal, want) {
			t.Errorf("normal instruction missing %q\n--- full ---\n%s", want, normal)
		}
	}
	for _, unwanted := range []string{"Ship full handoff parity", "check tests", "Architecture", "Scratchpad", "#501"} {
		if strings.Contains(normal, unwanted) {
			t.Errorf("normal instruction copies %q\n--- full ---\n%s", unwanted, normal)
		}
	}

	emergency := BuildSuccessorInstruction(HandoffInstructionInput{
		Requester:      "Odea",
		OldSession:     "dev@host#abcde",
		OriginalRole:   "Backend engineer",
		OriginalBrief:  "Deliver the failover fix.",
		EmergencyCause: UnavailableCauseSuspended,
		Threads:        threads,
		FallbackCredit: true,
	})
	for _, want := range []string{
		"⚠️ EMERGENCY RELAUNCH — there was a cut-off (subscription suspended by the human)",
		"WARNING — emergency relaunch after cut-off (no handoff note from predecessor)",
		"Cause: subscription suspended by the human.",
		"Odea did not summarize or guess what happened before.",
		"## Original role (verbatim)",
		"Backend engineer",
		"## Original brief from the initial launch (historical — may be superseded)",
		"Deliver the failover fix.",
		"Rebuild current state from your threads and local files first",
		"the previous session had no time to write a handoff note",
		"## Fetch your context from Odea",
	} {
		if !strings.Contains(emergency, want) {
			t.Errorf("emergency instruction missing %q\n--- full ---\n%s", want, emergency)
		}
	}

	for cause, wantLabel := range map[UnavailableCause]string{
		UnavailableCauseExhausted:      "subscription credit exhausted",
		UnavailableCauseSuspended:      "subscription suspended by the human",
		UnavailableCauseLaunchFailures: "repeated launch failures",
		UnavailableCauseNoteExpired:    "predecessor did not deposit a handoff note before the deadline",
	} {
		got := BuildSuccessorInstruction(HandoffInstructionInput{
			Requester:      "Odea",
			OldSession:     "dev@host#abcde",
			EmergencyCause: cause,
			Threads:        threads,
		})
		if !strings.Contains(got, "Cause: "+wantLabel+".") {
			t.Errorf("cause %q missing label %q\n%s", cause, wantLabel, got)
		}
	}
}

func TestSuccessorFirstSentenceStaysInside(t *testing.T) {
	now := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	thread := func(id int64, age time.Duration, outside, alone bool) HandoffThreadInventory {
		at := now.Add(-age)
		return HandoffThreadInventory{ID: id, Subject: fmt.Sprintf("thread %d", id), LastActivityAt: &at, Outside: outside, Alone: alone}
	}
	for _, tc := range []struct {
		name    string
		threads []HandoffThreadInventory
		where   string
		neutral bool
	}{
		{"most recent", []HandoffThreadInventory{thread(1, time.Hour, false, false), thread(2, 2*time.Hour, false, false)}, "#1", false},
		{"most recent read outside", []HandoffThreadInventory{thread(1, time.Hour, true, false), thread(2, 2*time.Hour, false, false)}, "#2", false},
		{"only alone is inside", []HandoffThreadInventory{thread(1, time.Hour, true, false), thread(2, 2*time.Hour, false, true)}, "#2", false},
		{"all read outside", []HandoffThreadInventory{thread(1, time.Hour, true, false), thread(2, 2*time.Hour, true, false)}, "#1", true},
		{"unknown threads", nil, "the last active of your threads (odea threads)", true},
	} {
		for _, emergency := range []bool{false, true} {
			got := BuildSuccessorInstruction(HandoffInstructionInput{HandoffNote: "Note.", Threads: tc.threads, FallbackCredit: emergency})
			if !strings.Contains(got, "sentence in "+tc.where+", and only there") {
				t.Errorf("%s (emergency %v): want the sentence in %s\n%s", tc.name, emergency, tc.where, got)
			}
			if neutral := strings.Contains(got, "one short neutral sentence"); neutral != tc.neutral {
				t.Errorf("%s (emergency %v): neutral = %v, want %v", tc.name, emergency, neutral, tc.neutral)
			}
			// Race condition: a closed target thread must never be reopened.
			wantClosed := "has been closed since, do not reopen it: post instead in the last of your threads still open (`odea threads`). If none is open, you have nothing to do: post nothing."
			if !strings.Contains(got, wantClosed) {
				t.Errorf("%s (emergency %v): missing closed-thread race condition\n%s", tc.name, emergency, got)
			}
			for _, want := range []string{"Odea waits for this message", "what it says of one must not reach another"} {
				if !strings.Contains(got, want) {
					t.Errorf("%s (emergency %v): missing %q", tc.name, emergency, want)
				}
			}
		}
	}
}

func TestResolveSuccessorModelEffortAndIsolation(t *testing.T) {
	m, r := ResolveSuccessorModelEffort(nil, "claude-opus-5-5", "high", false, "claude-code")
	if m != "claude-opus-5-5" || r != "high" {
		t.Fatalf("same-tool inherit = (%q, %q), want (claude-opus-5-5, high)", m, r)
	}

	m, r = ResolveSuccessorModelEffort(nil, "claude-opus-5-5", "max", true, "gemini")
	if m != "" || r != "" {
		t.Fatalf("cross-tool purge = (%q, %q), want empty", m, r)
	}

	expModel := "gemini-4-neon-high"
	expMax := "max"
	m, r = ResolveSuccessorModelEffort(&HandoffChoice{Tool: "gemini", Model: &expModel, Reasoning: &expMax}, "claude-opus-5-5", "max", true, "gemini")
	if m != "gemini-4-neon-high" || r != "" {
		t.Fatalf("cross-tool incompatible effort = (%q, %q), want (gemini-4-neon-high, \"\")", m, r)
	}

	prev := "worktree"
	if iso := IsolationForSuccessor(prev, "claude-code", false); iso != "worktree" {
		t.Fatalf("same-tool isolation = %q, want worktree", iso)
	}
	if iso := IsolationForSuccessor(prev, "gemini", true); iso != "" {
		t.Fatalf("cross-tool isolation = %q, want empty", iso)
	}
}

func TestReconcileModelEffort(t *testing.T) {
	if r := ReconcileModelEffort("gemini-4-neon-high", "medium"); r != "" {
		t.Fatalf("contradictory suffix effort = %q, want empty", r)
	}
	if r := ReconcileModelEffort("gemini-4-neon-high", "High"); r != "High" {
		t.Fatalf("matching suffix effort = %q, want it kept (case-insensitive)", r)
	}
	if r := ReconcileModelEffort("claude-opus-5-5", "high"); r != "high" {
		t.Fatalf("model without suffix = %q, want reasoning kept", r)
	}
	if r := ReconcileModelEffort("gemini-4-neon-high", ""); r != "" {
		t.Fatalf("empty reasoning = %q, want empty", r)
	}
}

func TestResolveSuccessorModelEffortSuffixReconciled(t *testing.T) {
	neonHigh := "gemini-4-neon-high"
	m, r := ResolveSuccessorModelEffort(
		&HandoffChoice{Tool: "gemini", Model: &neonHigh},
		"gemini-4-neon-medium", "medium", false, "gemini")
	if m != "gemini-4-neon-high" || r != "" {
		t.Fatalf("suffixed successor = (%q, %q), want (gemini-4-neon-high, \"\")", m, r)
	}
	if d := DetectLaunchConfigDrift("gemini", m, r, "gemini-4-neon-high", "high"); d != nil {
		t.Fatalf("reconciled pair must not drift, got %+v", d)
	}

	m, r = ResolveSuccessorModelEffort(nil, "gemini-4-neon-high", "high", false, "gemini")
	if m != "gemini-4-neon-high" || r != "high" {
		t.Fatalf("coherent suffixed pair = (%q, %q), want unchanged", m, r)
	}
	if d := DetectLaunchConfigDrift("gemini", m, r, "gemini-4-neon-high", "high"); d != nil {
		t.Fatalf("coherent pair must not drift, got %+v", d)
	}

	m, r = ResolveSuccessorModelEffort(nil, "claude-opus-5-5", "high", false, "claude-code")
	if m != "claude-opus-5-5" || r != "high" {
		t.Fatalf("unsuffixed pair = (%q, %q), want unchanged", m, r)
	}
}

func TestCheckHandoffAttachment(t *testing.T) {
	if reason := CheckHandoffAttachment(10, 10, 1, 1, "agora", "agora", ""); reason != "" {
		t.Fatalf("same agent should pass, got %q", reason)
	}
	if reason := CheckHandoffAttachment(10, 20, 1, 1, "agora", "agora", ""); reason == "" {
		t.Fatal("different agent without tool change should be refused")
	}
	if reason := CheckHandoffAttachment(10, 20, 1, 1, "agora", "agora", "gemini"); reason != "" {
		t.Fatalf("cross-tool same machine+repo should pass, got %q", reason)
	}
	if reason := CheckHandoffAttachment(10, 20, 1, 2, "agora", "agora", "gemini"); reason == "" {
		t.Fatal("cross-tool different machine should be refused")
	}
	if reason := CheckHandoffAttachment(10, 20, 1, 1, "agora", "other-repo", "gemini"); reason == "" {
		t.Fatal("cross-tool different repo should be refused")
	}
}

func TestDecideHandoffThreadRights(t *testing.T) {
	i64 := func(v int64) *int64 { return &v }

	tests := []struct {
		name string
		in   HandoffThreadRightsInput
		want HandoffThreadRightsTransfer
	}{
		{
			name: "same agent does not trigger cross-agent transfer",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     10,
				PredecessorRole:      "creator",
				CreatedBy:            10,
				CreatedSession:       i64(100),
				MandateHolder:        i64(10),
				MandateSession:       i64(100),
			},
			want: HandoffThreadRightsTransfer{},
		},
		{
			name: "invalid agent IDs do not transfer",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   0,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				CreatedBy:            0,
			},
			want: HandoffThreadRightsTransfer{},
		},
		{
			name: "cross-agent matching session transfers creator and mandate",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "creator",
				CreatedBy:            10,
				CreatedSession:       i64(100),
				MandateHolder:        i64(10),
				MandateSession:       i64(100),
			},
			want: HandoffThreadRightsTransfer{TransferCreator: true, TransferMandate: true},
		},
		{
			name: "cross-agent null sessions transfer when predecessor agent leaves thread",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "member",
				CreatedBy:            10,
				CreatedSession:       nil,
				MandateHolder:        i64(10),
				MandateSession:       nil,
				PredecessorStillIn:   false,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: true, TransferMandate: true},
		},
		{
			name: "cross-agent stale session pointers transfer when predecessor agent leaves thread",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "member",
				CreatedBy:            10,
				CreatedSession:       i64(99),
				MandateHolder:        i64(10),
				MandateSession:       i64(99),
				PredecessorStillIn:   false,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: true, TransferMandate: true},
		},
		{
			name: "cross-agent creator role transfers creator even when another session remains",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "creator",
				CreatedBy:            10,
				CreatedSession:       nil,
				MandateHolder:        i64(10),
				MandateSession:       nil,
				PredecessorStillIn:   true,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: true, TransferMandate: false},
		},
		{
			name: "cross-agent does not steal rights held by another remaining session of predecessor agent",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "member",
				CreatedBy:            10,
				CreatedSession:       i64(101),
				MandateHolder:        i64(10),
				MandateSession:       i64(101),
				PredecessorStillIn:   true,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: false, TransferMandate: false},
		},
		{
			name: "cross-agent does not steal agent-level rights while another session remains",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "member",
				CreatedBy:            10,
				CreatedSession:       nil,
				MandateHolder:        i64(10),
				MandateSession:       nil,
				PredecessorStillIn:   true,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: false, TransferMandate: false},
		},
		{
			name: "cross-agent transfers session-owned rights even if another session of predecessor remains",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "member",
				CreatedBy:            10,
				CreatedSession:       i64(100),
				MandateHolder:        i64(10),
				MandateSession:       i64(100),
				PredecessorStillIn:   true,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: true, TransferMandate: true},
		},
		{
			name: "cross-agent never steals third-party creator or mandate",
			in: HandoffThreadRightsInput{
				PredecessorAgentID:   10,
				PredecessorSessionID: 100,
				SuccessorAgentID:     20,
				PredecessorRole:      "creator",
				CreatedBy:            30,
				CreatedSession:       i64(300),
				MandateHolder:        i64(30),
				MandateSession:       i64(300),
				PredecessorStillIn:   false,
			},
			want: HandoffThreadRightsTransfer{TransferCreator: false, TransferMandate: false},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DecideHandoffThreadRights(tc.in)
			if got != tc.want {
				t.Fatalf("DecideHandoffThreadRights(%+v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestEvaluateHandoffReturnAndCooldown(t *testing.T) {
	base := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	doneH := Handoff{ID: 1, State: HandoffStateDone, DoneAt: &base}

	st := EvaluateHandoffReturn(doneH, nil, base.Add(5*time.Minute), 10)
	if st == nil || st.State != HandoffReturnExpected {
		t.Fatalf("expected state 'expected', got %+v", st)
	}

	st = EvaluateHandoffReturn(doneH, nil, base.Add(11*time.Minute), 10)
	if st == nil || st.State != HandoffReturnSilent {
		t.Fatalf("expected state 'silent', got %+v", st)
	}

	retAt := base.Add(2 * time.Minute)
	st = EvaluateHandoffReturn(doneH, &retAt, base.Add(20*time.Minute), 10)
	if st == nil || st.State != HandoffReturnReturned || st.ReturnedAt == nil || !st.ReturnedAt.Equal(retAt) {
		t.Fatalf("expected state 'returned', got %+v", st)
	}

	if !HandoffReturnCooldownActive(&retAt, &base, retAt.Add(29*time.Minute)) {
		t.Fatal("expected cooldown active at +29m")
	}
	if HandoffReturnCooldownActive(&retAt, &base, retAt.Add(30*time.Minute)) {
		t.Fatal("expected cooldown expired at +30m")
	}

	if !HandoffSoftEndShouldWait(true, &base, base.Add(4*time.Minute)) {
		t.Fatal("expected soft end wait while in-turn within 5m")
	}
	if HandoffSoftEndShouldWait(true, &base, base.Add(5*time.Minute)) {
		t.Fatal("expected soft end force after 5m")
	}
	if HandoffSoftEndShouldWait(false, &base, base.Add(1*time.Minute)) {
		t.Fatal("expected immediate end when idle")
	}
}

func TestTruncateBreadcrumbLineMultiByteBoundaries(t *testing.T) {
	cases := []struct {
		name string
		char string
	}{
		{"accented letter", "é"},
		{"em dash", "—"},
		{"typographic apostrophe", "’"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := strings.Repeat("a", HandoffBreadcrumbMax-4) + tc.char + strings.Repeat("b", 50)
			got := TruncateBreadcrumbLine(line)
			if !utf8.ValidString(got) {
				t.Fatalf("truncated line is not valid UTF-8: %q", got)
			}
			if n := utf8.RuneCountInString(got); n != HandoffBreadcrumbMax {
				t.Fatalf("truncated line has %d runes, want %d: %q", n, HandoffBreadcrumbMax, got)
			}
			if !strings.HasSuffix(got, "...") {
				t.Fatalf("truncated line missing ellipsis: %q", got)
			}
			if !strings.Contains(got, tc.char) {
				t.Fatalf("truncated line lost the boundary character %q: %q", tc.char, got)
			}
		})
	}

	short := "Handoff requested by owner"
	if got := TruncateBreadcrumbLine(short); got != short {
		t.Fatalf("short line changed: %q", got)
	}
	exact := strings.Repeat("é", HandoffBreadcrumbMax)
	if got := TruncateBreadcrumbLine(exact); got != exact {
		t.Fatalf("at-limit line changed: %d runes", utf8.RuneCountInString(got))
	}

	long := TruncateBreadcrumbLine(strings.Repeat("é", HandoffBreadcrumbMax+100))
	if !utf8.ValidString(long) || utf8.RuneCountInString(long) != HandoffBreadcrumbMax || !strings.HasSuffix(long, "...") {
		t.Fatalf("all-multi-byte truncation wrong: %q", long)
	}
}

func TestHandoffLineLaunchedLiveDetails(t *testing.T) {
	legacy := []HandoffLaunchedSession{{ActionID: 77, Role: "sub-worker"}}
	got := HandoffLineLaunched(legacy, 0)
	if !strings.HasSuffix(got, `#77 "sub-worker".`) {
		t.Fatalf("legacy launched line must stay unchanged: %q", got)
	}

	tid := int64(4885)
	full := []HandoffLaunchedSession{{ActionID: 12726, Role: "Worker", Code: "abcde", State: "working", PrimaryThreadID: &tid}}
	got = HandoffLineLaunched(full, 0)
	if !strings.Contains(got, `#12726 "Worker" (abcde, working, #4885)`) {
		t.Fatalf("enriched launched line wrong: %q", got)
	}

	partial := []HandoffLaunchedSession{{ActionID: 42, Role: "Worker", Code: "abcde", State: "idle"}}
	got = HandoffLineLaunched(partial, 0)
	if !strings.Contains(got, `#42 "Worker" (abcde, idle)`) {
		t.Fatalf("partial launched line wrong: %q", got)
	}
}

func TestHandoffLineLaunchedCountsTheSessionsLeftOut(t *testing.T) {
	var launched []HandoffLaunchedSession
	for id := int64(1); id <= HandoffLaunchedListMax; id++ {
		launched = append(launched, HandoffLaunchedSession{ActionID: id, Role: "Worker"})
	}
	got := HandoffLineLaunched(launched, 5)
	if !strings.HasSuffix(got, "… and 17 more.") {
		t.Fatalf("the sessions not shown must be counted: %q", got)
	}
	if got := HandoffLineLaunched(launched[:3], 0); strings.Contains(got, "more") {
		t.Fatalf("nothing left out, nothing to count: %q", got)
	}
}

func TestClassifyChildSessionState(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		baseState string
		inTurn    bool
		want      string
	}{
		{name: "idle without turn stays idle", baseState: "idle", inTurn: false, want: "idle"},
		{name: "idle with turn becomes working", baseState: "idle", inTurn: true, want: "working"},
		{name: "unreachable without turn stays unreachable", baseState: "unreachable", inTurn: false, want: "unreachable"},
		{name: "unreachable with turn becomes working", baseState: "unreachable", inTurn: true, want: "working"},
		{name: "hibernated stays hibernated even with turn", baseState: HandoffStateHibernated, inTurn: true, want: HandoffStateHibernated},
		{name: "pending stays pending even with turn", baseState: "pending", inTurn: true, want: "pending"},
		{name: "legacy empty state stays empty", baseState: "", inTurn: true, want: ""},
	}
	for _, tc := range cases {
		if got := ClassifyChildSessionState(tc.baseState, tc.inTurn); got != tc.want {
			t.Errorf("%s: ClassifyChildSessionState(%q, %v) = %q, want %q", tc.name, tc.baseState, tc.inTurn, got, tc.want)
		}
	}
}

func TestBuildSuccessorInstructionOpenDecisionCards(t *testing.T) {
	now := time.Date(2026, 12, 15, 22, 10, 0, 0, time.UTC)
	threads := []HandoffThreadInventory{{ID: 42, Subject: "Cards", LastActivityAt: &now, OpenCards: []HandoffCardSummary{
		{MessageID: 12345, To: "human@host", PromptExcerpt: "Choose the deployment strategy."},
	}}}
	for _, cause := range []UnavailableCause{"", UnavailableCauseNoteExpired} {
		got := BuildSuccessorInstruction(HandoffInstructionInput{
			Requester: "coord@host", OldSession: "dev@host#abcde",
			HandoffNote: "note", Threads: threads, EmergencyCause: cause,
		})
		if !strings.Contains(got, "#12345 (thread #42)") || !strings.Contains(got, "`odea show-request <message>`") {
			t.Errorf("open card not named (cause %q):\n%s", cause, got)
		}
		if strings.Contains(got, "Choose the deployment strategy.") {
			t.Errorf("card text copied (cause %q):\n%s", cause, got)
		}
	}
}

// The fetch section is read by every successor: its text is pinned here and must stay within its size budget.
func TestSuccessorFetchLinesDoNotGrow(t *testing.T) {
	got := strings.Join(successorFetchLines(), "\n")
	want := "\n## Fetch your context from Odea (none of it is copied here)\n" +
		"- `odea threads`: your threads; `odea requests`: what awaits you.\n" +
		"- Before working in a thread: `odea recall <thread>` (first one now, others when you start there); " +
		"not enough: `odea read <thread> -n <count>`.\n" +
		"- Documents, pinned ones first: `odea doc <thread>`; attachments: `odea file <thread>`.\n" +
		"- `odea whoami`: your spawned sessions still alive.\n" +
		"Read what the work in front of you needs: a whole long thread fills your context."
	if got != want {
		t.Fatalf("fetch section changed:\n%s", got)
	}
	const sizeBeforeRecall = 505
	if n := utf8.RuneCountInString(got); n > sizeBeforeRecall {
		t.Fatalf("fetch section has %d runes; limit %d", n, sizeBeforeRecall)
	}
}

func TestManualHandoffNoNoteCause(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Minute)

	cases := []struct {
		name string
		st   DeliverySessionState
		want UnavailableCause
	}{
		{name: "normal", st: DeliverySessionState{}, want: ""},
		{name: "suspended", st: DeliverySessionState{Suspended: true}, want: UnavailableCauseSuspended},
		{name: "credit paused nil until", st: DeliverySessionState{CreditPaused: true}, want: UnavailableCauseExhausted},
		{name: "credit paused future until", st: DeliverySessionState{CreditPaused: true, CreditPausedUntil: &future}, want: UnavailableCauseExhausted},
		{name: "credit paused past until", st: DeliverySessionState{CreditPaused: true, CreditPausedUntil: &past}, want: ""},
		{name: "delivery blocked turn", st: DeliverySessionState{DeliveryBlocked: "turn"}, want: UnavailableCauseTurnCut},
		{name: "turn failure quota", st: DeliverySessionState{DeliveryBlockedAuthor: "turn", TurnFailureKind: string(apiv3.TurnFailureQuota)}, want: UnavailableCauseTurnCut},
		{name: "other delivery block", st: DeliverySessionState{DeliveryBlocked: "permission pending"}, want: ""},
	}
	for _, tc := range cases {
		if got := tc.st.ManualHandoffNoNoteCause(now); got != tc.want {
			t.Errorf("%s: ManualHandoffNoNoteCause = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHandoffRequestLine(t *testing.T) {
	due := time.Date(2026, 12, 27, 10, 15, 0, 0, time.UTC)
	pausedParams, _ := json.Marshal(map[string]any{"fallback_credit": true})
	noteParams, _ := json.Marshal(map[string]any{"fallback_credit": false})

	if got := HandoffRequestLine(Handoff{State: HandoffStateLaunch, DueAt: &due, Parameters: pausedParams}); !strings.Contains(got, "without a handoff note") {
		t.Fatalf("paused launch line = %q, want no-note launch text", got)
	}
	if got := HandoffRequestLine(Handoff{State: HandoffStateLaunch, DueAt: &due, Parameters: noteParams}); got != "successor launch queued" {
		t.Fatalf("launch line = %q, want %q", got, "successor launch queued")
	}
	if got := HandoffRequestLine(Handoff{State: HandoffStateNote, DueAt: &due}); got != "writing its handoff note (before 10:15 UTC)" {
		t.Fatalf("note line = %q", got)
	}
}

func TestBuildSuccessorInstructionWarmHibernateOmitsForcedPost(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	threads := []HandoffThreadInventory{
		{ID: 10, Subject: "Shared", LastActivityAt: &now, Participants: []string{"coord@host"}},
		{ID: 11, Subject: "Watch", LastActivityAt: &now, Alone: true, Wakeups: []HandoffWakeupSummary{{Number: 1, NextFire: "15:30 UTC", Cadence: "every 30m", Text: "check"}}},
	}
	got := BuildSuccessorInstruction(HandoffInstructionInput{
		Automatic:   true,
		OldSession:  "watcher@host#abcde",
		HandoffNote: "## Role\nWatcher.",
		Threads:     threads,
	})
	for _, forbidden := range []string{
		"First, before anything else:",
		"Odea waits for this message to know you are back.",
		"post one short sentence",
	} {
		if strings.Contains(got, forbidden) {
			t.Errorf("automatic warm-hibernate brief must not contain %q\n%s", forbidden, got)
		}
	}
	if !strings.Contains(got, "The handoff note covers all your threads: what it says of one must not reach another.") {
		t.Errorf("automatic warm-hibernate brief missing note confidentiality line\n%s", got)
	}
}

func TestBuildSuccessorInstructionAloneExemptsActiveWakeups(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	shared := HandoffThreadInventory{ID: 10, Subject: "Shared", LastActivityAt: &now, Participants: []string{"coord@host"}}
	aloneWithWakeup := HandoffThreadInventory{
		ID:             11,
		Subject:        "Scheduled watch",
		LastActivityAt: &now,
		Alone:          true,
		Wakeups:        []HandoffWakeupSummary{{Number: 1, NextFire: "15:30 UTC", Cadence: "every 30m", Text: "check"}},
	}
	aloneWithoutWakeup := HandoffThreadInventory{
		ID:             12,
		Subject:        "Leftover scratch",
		LastActivityAt: &now,
		Alone:          true,
	}

	onlyWakeup := BuildSuccessorInstruction(HandoffInstructionInput{
		OldSession:  "dev@host#abcde",
		Requester:   "coord@host",
		HandoffNote: "Note.",
		Threads:     []HandoffThreadInventory{shared, aloneWithWakeup},
	})
	if strings.Contains(onlyWakeup, "It was alone in some threads") {
		t.Errorf("thread with active wakeup must be exempted from alone warning\n%s", onlyWakeup)
	}

	mixed := BuildSuccessorInstruction(HandoffInstructionInput{
		OldSession:  "dev@host#abcde",
		Requester:   "coord@host",
		HandoffNote: "Note.",
		Threads:     []HandoffThreadInventory{shared, aloneWithWakeup, aloneWithoutWakeup},
	})
	if !strings.Contains(mixed, "It was alone in some threads (#12).") {
		t.Errorf("expected alone warning for #12 only, got:\n%s", mixed)
	}
}

func TestCheckSessionHandoffCreation(t *testing.T) {
	t.Parallel()
	for _, allowed := range []HandoffState{"", HandoffStateAbandoned} {
		if ref := CheckSessionHandoffCreation(42, allowed); ref != nil {
			t.Fatalf("state %q: got refusal %v, want nil", allowed, ref)
		}
	}
	doneRef := CheckSessionHandoffCreation(42, HandoffStateDone)
	if doneRef == nil || doneRef.Status != 409 || doneRef.Code != apiv3.CodeHandoffCompleted {
		t.Fatalf("done state: got %+v, want 409 %s", doneRef, apiv3.CodeHandoffCompleted)
	}
	if !strings.Contains(strings.ToLower(doneRef.WhatToDo), "stop") {
		t.Fatalf("done WhatToDo must instruct session to stop: %q", doneRef.WhatToDo)
	}
	for _, active := range []HandoffState{HandoffStateNote, HandoffStateLaunch, HandoffStateHibernated} {
		ref := CheckSessionHandoffCreation(42, active)
		if ref == nil || ref.Status != 409 || ref.Code != apiv3.CodeHandoffInProgress {
			t.Fatalf("active state %q: got %+v, want 409 %s", active, ref, apiv3.CodeHandoffInProgress)
		}
	}
}

func TestHandoffRequiresImmediateEnd(t *testing.T) {
	t.Parallel()
	if HandoffRequiresImmediateEnd("Normal note.", false, false) {
		t.Fatal("normal handoff must not require immediate end")
	}
	if !HandoffRequiresImmediateEnd("Normal note.", true, false) {
		t.Fatal("fallbackCredit must require immediate end")
	}
	if !HandoffRequiresImmediateEnd("Normal note.", false, true) {
		t.Fatal("creditSwitch must require immediate end")
	}
	if !HandoffRequiresImmediateEnd(ExpiredHandoffRescueNote, false, false) {
		t.Fatal("emergency rescue note must require immediate end")
	}
}

func TestSuccessorInstructionCopiesOpenRequestsOnlyWithoutANote(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	older := now.Add(-time.Hour)
	input := HandoffInstructionInput{Requester: "coord", OldSession: "dev#abcde", Threads: []HandoffThreadInventory{
		{ID: 1, Subject: "Old", LastActivityAt: &older, RequestsForMe: []OpenRequestResume{
			{ID: 11, State: WelcomeRequestStatePending, At: now, Author: "a", Content: "older thread\nsecond line"},
		}},
		{ID: 2, Subject: "New", LastActivityAt: &now, RequestsForMe: []OpenRequestResume{
			{ID: 21, State: WelcomeRequestStatePending, At: now, Author: "b", Content: "newer thread"},
		}},
		{ID: 3, Subject: "Broken", LastActivityAt: &older, RequestsUnread: true},
	}}
	got := BuildSuccessorInstruction(input)
	for _, want := range []string{
		"## Open requests assigned to you (verbatim)",
		"what one says must not reach another",
		"Open requests of thread #3 could not be read: check `odea requests --thread 3`.",
		"### Thread #2 \"New\"\n--- request #21",
		"### Thread #1 \"Old\"\n--- request #11",
		"older thread\nsecond line\n--- end of request #11",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Index(got, "### Thread #2") > strings.Index(got, "### Thread #1") {
		t.Errorf("the most active thread comes first:\n%s", got)
	}

	input.HandoffNote = "Next: finish."
	if got := BuildSuccessorInstruction(input); strings.Contains(got, "Open requests assigned") || strings.Contains(got, "newer thread") {
		t.Errorf("a handoff with a note stays unchanged:\n%s", got)
	}
	input.EmergencyCause = UnavailableCauseExhausted
	if got := BuildSuccessorInstruction(input); !strings.Contains(got, "newer thread") {
		t.Errorf("an emergency relaunch copies them:\n%s", got)
	}

	for i := range 20 {
		input.Threads[0].RequestsForMe = append(input.Threads[0].RequestsForMe, OpenRequestResume{
			ID: int64(100 + i), State: WelcomeRequestStatePending, At: now, Author: "a", Content: strings.Repeat("x", 20_000),
		})
	}
	got = BuildSuccessorInstruction(input)
	section := got[strings.Index(got, "\n## Open requests assigned"):strings.Index(got, "\n## WARNING")]
	if n := utf8.RuneCountInString(section); n > successorOpenRequestsRunes || strings.Contains(section, "xxxx") {
		t.Errorf("section of %d runes:\n%s", n, section)
	}
}
