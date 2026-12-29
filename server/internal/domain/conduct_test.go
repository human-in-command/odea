package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func i64ptr(v int64) *int64 { return &v }

func TestJournalRunMessagesAndExemptions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	me := ConductAuthor{AgentID: i64ptr(10), SessionID: i64ptr(100)}
	other := ConductAuthor{AgentID: i64ptr(20), SessionID: i64ptr(200)}

	t.Run("initial short ack plus real answer counts as 1", func(t *testing.T) {
		// 350-char ack is within ConductAckMaxChars (400).
		ack350 := strings.Repeat("checking ", 38) + "now."
		recent := []ConductRecentMessage{
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: ack350, CreatedAt: now.Add(-10 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Please inspect.", CreatedAt: now.Add(-60 * time.Second)},
		}
		if got := JournalRunMessages(recent, me, now, 20, false); got != 1 {
			t.Fatalf("JournalRunMessages = %d, want 1", got)
		}
	})

	t.Run("system trace between ack and answer does not break exemption", func(t *testing.T) {
		recent := []ConductRecentMessage{
			{ID: 3, Kind: MessageKindSystem, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Event: "document", CreatedAt: now.Add(-5 * time.Second)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "On it.", CreatedAt: now.Add(-10 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Go ahead.", CreatedAt: now.Add(-60 * time.Second)},
		}
		if got := JournalRunMessages(recent, me, now, 20, false); got != 1 {
			t.Fatalf("JournalRunMessages = %d, want 1", got)
		}
	})

	t.Run("consecutive long messages trigger journal and burst", func(t *testing.T) {
		longBody := strings.Repeat("detailed report ", 30) // > ConductAckMaxChars (400)
		recent := []ConductRecentMessage{
			{ID: 3, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-15 * time.Second)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-30 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Start.", CreatedAt: now.Add(-120 * time.Second)},
		}
		run := JournalRunMessages(recent, me, now, 20, false)
		if run != 3 {
			t.Fatalf("JournalRunMessages = %d, want 3", run)
		}
		if rem := JournalReminder(run, 3); rem == nil || rem.Rule != ConductRuleJournal {
			t.Fatalf("JournalReminder = %+v, want journal reminder", rem)
		}
		if !JournalRefused(run, 3) {
			t.Fatal("expected JournalRefused(3, 3) == true")
		}
		if JournalRefused(run, 0) {
			t.Fatal("expected JournalRefused(3, 0) == false when disabled")
		}
	})

	t.Run("question paired with explanation is exempted", func(t *testing.T) {
		longBody := strings.Repeat("context ", 60)
		recent := []ConductRecentMessage{
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-10 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Start.", CreatedAt: now.Add(-60 * time.Second)},
		}
		if got := JournalRunMessages(recent, me, now, 20, true); got != 1 {
			t.Fatalf("JournalRunMessages(question) = %d, want 1", got)
		}
	})

	t.Run("periodic signs of life >= 8 min apart break journal run", func(t *testing.T) {
		longBody := strings.Repeat("progress update ", 30)
		recent := []ConductRecentMessage{
			{ID: 4, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-10 * time.Minute)},
			{ID: 3, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-20 * time.Minute)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-30 * time.Minute)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Go.", CreatedAt: now.Add(-35 * time.Minute)},
		}
		if got := JournalRunMessages(recent, me, now, 20, false); got != 1 {
			t.Fatalf("JournalRunMessages(10m heartbeats) = %d, want 1", got)
		}
		// Exact 8-minute boundary also exempts.
		atBoundary := []ConductRecentMessage{
			{ID: 3, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-ConductJournalHeartbeatGap)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-2 * ConductJournalHeartbeatGap)},
		}
		if got := JournalRunMessages(atBoundary, me, now, 20, false); got != 1 {
			t.Fatalf("JournalRunMessages(8m boundary) = %d, want 1", got)
		}
		// Rapid monologue (< 8m) after an older 10m heartbeat still counts the rapid run.
		mixed := []ConductRecentMessage{
			{ID: 4, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-1 * time.Minute)},
			{ID: 3, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-2 * time.Minute)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-12 * time.Minute)},
		}
		if got := JournalRunMessages(mixed, me, now, 20, false); got != 3 {
			t.Fatalf("JournalRunMessages(rapid burst after heartbeat) = %d, want 3", got)
		}
	})

	t.Run("additional human question batch is exempted from journal and burst", func(t *testing.T) {
		qOpt := []byte(`["Option A","Option B"]`)
		longBody := strings.Repeat("context ", 60)
		// 4 consecutive question cards alone (--additional batch).
		cardsOnly := []ConductRecentMessage{
			{ID: 4, Kind: MessageKindRequest, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "Q3", Options: qOpt, ForHuman: true, CreatedAt: now.Add(-2 * time.Second)},
			{ID: 3, Kind: MessageKindRequest, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "Q2", Options: qOpt, ForHuman: true, CreatedAt: now.Add(-4 * time.Second)},
			{ID: 2, Kind: MessageKindRequest, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "Q1", Options: qOpt, ForHuman: true, CreatedAt: now.Add(-6 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Go.", CreatedAt: now.Add(-60 * time.Second)},
		}
		if got := JournalRunMessages(cardsOnly, me, now, 20, true); got != 1 {
			t.Fatalf("JournalRunMessages(4-card batch) = %d, want 1", got)
		}
		// 1 explanation + 3 additional question cards.
		withExpl := []ConductRecentMessage{
			{ID: 4, Kind: MessageKindRequest, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "Q2", Options: qOpt, ForHuman: true, CreatedAt: now.Add(-2 * time.Second)},
			{ID: 3, Kind: MessageKindRequest, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: "Q1", Options: qOpt, ForHuman: true, CreatedAt: now.Add(-4 * time.Second)},
			{ID: 2, Kind: MessageKindMessage, AuthorAgent: me.AgentID, AuthorSession: me.SessionID, Content: longBody, CreatedAt: now.Add(-10 * time.Second)},
			{ID: 1, Kind: MessageKindMessage, AuthorAgent: other.AgentID, AuthorSession: other.SessionID, Content: "Go.", CreatedAt: now.Add(-60 * time.Second)},
		}
		if got := JournalRunMessages(withExpl, me, now, 20, true); got != 1 {
			t.Fatalf("JournalRunMessages(expl + 3-card batch) = %d, want 1", got)
		}
	})
}

func TestConductRemindersAndPrioritySelection(t *testing.T) {
	t.Parallel()
	tooLong := LongReminder(MessageKindMessage, 2000, false, 1500)
	if tooLong == nil || tooLong.Rule != ConductRuleTooLong {
		t.Fatalf("LongReminder = %+v, want too_long", tooLong)
	}
	if strings.Contains(tooLong.Line, "no narrative") || !strings.Contains(tooLong.Line, "full message in one click") {
		t.Fatalf("LongReminder.Line = %q, want summary-first guidance", tooLong.Line)
	}
	if LongReminder(MessageKindMessage, 2000, true, 1500) != nil {
		t.Fatal("expected nil LongReminder when summary is provided")
	}
	if LongReminder(MessageKindRequest, 2000, false, 1500) != nil {
		t.Fatal("expected nil LongReminder for request cards")
	}
	journal := JournalReminder(4, 3)
	goalStale := GoalOldReminder(42, true, "2026-11-01", 1)
	if goalStale == nil || goalStale.Rule != ConductRuleGoalStale || !strings.Contains(goalStale.Line, "2026-11-01") {
		t.Fatalf("GoalOldReminder = %+v", goalStale)
	}
	if !strings.Contains(goalStale.Line, "odea goal 42 --confirm") || !strings.Contains(goalStale.Line, `odea goal 42 "`) {
		t.Fatalf("GoalOldReminder must cite both update and --confirm commands, got %q", goalStale.Line)
	}
	if strings.Contains(strings.ToLower(goalStale.Line), "leave it as is") {
		t.Fatalf("GoalOldReminder must not instruct agents to leave it as is: %q", goalStale.Line)
	}

	picked := SelectConductReminder(goalStale, journal, tooLong)
	if len(picked) != 1 || picked[0].Rule != ConductRuleTooLong {
		t.Fatalf("SelectConductReminder = %+v, want [too_long]", picked)
	}

	poor := PoorQuestionReminder("owner@odea", nil, "Short?", false)
	picked = SelectConductReminder(tooLong, poor)
	if len(picked) != 1 || picked[0].Rule != ConductRuleQuestionTooThin {
		t.Fatalf("SelectConductReminder = %+v, want [question_too_thin]", picked)
	}
}

func TestIsSilentSystemEvent(t *testing.T) {
	t.Parallel()
	silentCases := []struct {
		event string
		data  string
	}{
		{"renamed", `{"session":"worker#abc"}`},
		{"renamed", `{"access":"free"}`},
		{"renamed", `{"acces":"libre"}`},
		{"document", `{"files":2}`},
		{"document", `{"fichiers":2}`},
		{"document", `{"archive_doc":"archiver"}`},
		{"document", `{"pin_doc":"pin"}`},
		{"document", `{"epingle_doc":"epingler"}`},
		{"document", `{"version":2}`},
		{"document", `{"action":"ready","title":"Spec","by":"worker"}`},
		{"document", `{"action":"ready","files":2,"title":"Spec"}`},
		{"document", `{"action":"attach","files":2,"title":"Spec"}`},
		{"block_status", `{"block":1}`},
		{"block_remark", `{"bloc":1}`},
		{"document_remark", `{"document":9}`},
		{"effort", `{"session":"worker#abc"}`},
		{"end_warned", `{"session":"worker#abc"}`},
		{"goal", `{"confirmed":true,"goal":"Ship v1","qui":"worker@box"}`},
		{"goal", `{"reconfirme":true,"but":"Ship v1","qui":"worker@box"}`},
		{"waiting_turn", `{"session":"worker#abc"}`},
		{"waiting_turn", ``},
		{"access_changed", `{}`},
		{"access_changed", `{"actor":{"name":"alice@odea"},"from":"free","to":"invitation"}`},
		{"invited", `{"successor":"worker#xyz"}`},
		{"invited", `{"releve":"worker#xyz"}`},
		{"invited", `{"handoff_id":42,"successor_session_id":99,"by":"handoff"}`},
		{"invited", `{"provider_label":"Anthropic"}`},
		{"invited", `{"provider_libelle":"Anthropic"}`},
		{"invited", `{"by":"credit_exhausted","provider":"anthropic","session":"worker#abc"}`},
		{"invited", `{"by":"credit_moved"}`},
		{"invited", `{"cause":"credit_moved"}`},
	}
	for _, tc := range silentCases {
		if !IsSilentSystemEvent(tc.event, []byte(tc.data)) {
			t.Errorf("IsSilentSystemEvent(%q, %q) = false, want true", tc.event, tc.data)
		}
		if !IsSilentSystemMessage(MessageKindSystem, tc.event, []byte(tc.data)) {
			t.Errorf("IsSilentSystemMessage(system, %q, %q) = false, want true", tc.event, tc.data)
		}
		if IsSilentSystemMessage(MessageKindMessage, tc.event, []byte(tc.data)) {
			t.Errorf("IsSilentSystemMessage(message, %q, %q) = true, want false", tc.event, tc.data)
		}
	}

	deliveredCases := []struct {
		event string
		data  string
	}{
		{"renamed", `{"old":"A","new":"B"}`},
		{"renamed", `{"session":null}`},
		{"document", `{"title":"Spec","by":"worker"}`},
		{"document", `{"files":null}`},
		{"document", `{"action":"attach","title":"Spec","by":"worker"}`},
		{"document", `{"action":"detach","title":"Spec","by":"worker"}`},
		{"block_status", `{"block":null}`},
		{"block_remark", `{"bloc":null}`},
		{"document_remark", `{"document":null}`},
		{"effort", `{"session":null}`},
		{"end_warned", `{"session":null}`},
		{"invited", `{"invite":"peer@host"}`},
		{"invited", `{"cause":"requested","invitee":"peer@host"}`},
		{"invited", `{"successor":null,"credit":null}`},
		{"opened", ``},
		{"goal", `{"goal":"Ship v1","qui":"worker@box"}`},
		{"goal", `{"confirmed":"true"}`},
		{"goal", `{"confirmed":null}`},
		{"goal", `{"goal":"Ship v2","ancien":"Ship v1","qui":"worker@box"}`},
		{"closed", `{"conclusion":"Done"}`},
	}
	for _, tc := range deliveredCases {
		if IsSilentSystemEvent(tc.event, []byte(tc.data)) {
			t.Errorf("IsSilentSystemEvent(%q, %q) = true, want false", tc.event, tc.data)
		}
		if IsSilentSystemMessage(MessageKindSystem, tc.event, []byte(tc.data)) {
			t.Errorf("IsSilentSystemMessage(system, %q, %q) = true, want false", tc.event, tc.data)
		}
	}
}

func TestReactionNotificationLineAndExcerpt(t *testing.T) {
	t.Parallel()
	md := "# Title\n- **First** item with [link](https://example.test)\n- `code` second"
	got := ReadableText(md)
	if strings.Contains(got, "#") || strings.Contains(got, "**") || strings.Contains(got, "https://") {
		t.Fatalf("ReadableText did not strip markdown: %q", got)
	}
	if !strings.Contains(got, "· code second") {
		t.Fatalf("ReadableText missing bullet separator: %q", got)
	}

	line := ReactionNotificationLine("owner@odea", "👍", 99, strings.Repeat("word ", 60))
	if !strings.Contains(line, ReactionNoReplyFooter) {
		t.Fatalf("ReactionNotificationLine missing footer: %q", line)
	}
	if utf8.RuneCountInString(line) > ReactionBreadcrumbMaxLen {
		t.Fatalf("ReactionNotificationLine length = %d > %d: %q", utf8.RuneCountInString(line), ReactionBreadcrumbMaxLen, line)
	}
}

func TestDerivedAgentNameAndRoleNormalization(t *testing.T) {
	t.Parallel()
	if got := DerivedAgentName("claude-code", "My_Project"); got != "my-project-claude" {
		t.Fatalf("DerivedAgentName = %q, want my-project-claude", got)
	}
	if got := DerivedAgentName("gemini", ""); got != "none-gemini" {
		t.Fatalf("DerivedAgentName(empty repo) = %q, want none-gemini", got)
	}
	longRepo := strings.Repeat("a", 80)
	derived := DerivedAgentName("claude-code", longRepo)
	if len(derived) > 63 || !strings.HasSuffix(derived, "-claude") {
		t.Fatalf("DerivedAgentName(long) = %q (len %d)", derived, len(derived))
	}

	if NormalizeRoleKey("  Révision Équipe ") != NormalizeRoleKey("revision equipe") {
		t.Fatalf("NormalizeRoleKey mismatch: %q vs %q", NormalizeRoleKey("  Révision Équipe "), NormalizeRoleKey("revision equipe"))
	}
}

func TestDerivedAgentNameEveryShippedTool(t *testing.T) {
	t.Parallel()

	wantByTool := map[string]string{
		"claude-code":    "my-project-claude",
		"claude-desktop": "my-project-claude-desktop",
		"codex":          "my-project-codex",
		"copilot":        "my-project-copilot",
		"cursor-agent":   "my-project-cursor-agent",
		"cursor-ide":     "my-project-cursor-ide",
		"dsh":            "my-project-dsh",
		"gemini":         "my-project-gemini",
		"grok":           "my-project-grok",
		"opencode":       "my-project-opencode",
		"pi":             "my-project-pi",
		"vibe":           "my-project-vibe",
		"zcode":          "my-project-zcode",
	}
	shippedTools := ShippedModelCatalog().Tools
	if len(shippedTools) != len(wantByTool) {
		t.Fatalf("shipped tools count = %d, want %d (update table test)", len(shippedTools), len(wantByTool))
	}
	for tool := range shippedTools {
		want, ok := wantByTool[tool]
		if !ok {
			t.Fatalf("missing expected derived name for shipped tool %q", tool)
		}
		if got := DerivedAgentName(tool, "My_Project"); got != want {
			t.Errorf("DerivedAgentName(%q, My_Project) = %q, want %q", tool, got, want)
		}
	}
	if got := DerivedAgentName("custom-cli", "My_Project"); got != "my-project-custom-cli" {
		t.Errorf("DerivedAgentName(unknown) = %q, want my-project-custom-cli", got)
	}
	if got := DerivedAgentName("", "My_Project"); got != "my-project-agent" {
		t.Errorf("DerivedAgentName(empty) = %q, want my-project-agent", got)
	}
}

func TestGoalReminderTurnsFirmAndComesFirst(t *testing.T) {
	t.Parallel()
	second := GoalOldReminder(42, true, "2026-11-01", GoalFirmReminderFrom-1)
	if second.Firm || strings.Contains(second.Line, "reminder ") {
		t.Fatalf("advising reminder = %+v", second)
	}
	firm := GoalOldReminder(42, true, "2026-11-01", GoalFirmReminderFrom)
	if !firm.Firm || !strings.HasPrefix(firm.Line, "reminder 3: ") {
		t.Fatalf("firm reminder = %+v", firm)
	}
	if !strings.Contains(firm.Line, "odea goal 42 --confirm") || !strings.Contains(firm.Line, `odea goal 42 "`) {
		t.Fatalf("firm reminder must cite both commands, got %q", firm.Line)
	}
	poor := PoorQuestionReminder("owner@odea", nil, "Short?", false)
	if picked := SelectConductReminder(poor, second); picked[0].Rule != ConductRuleQuestionTooThin {
		t.Fatalf("advising goal reminder must rank last, got %+v", picked)
	}
	if picked := SelectConductReminder(poor, firm); picked[0].Rule != ConductRuleGoalStale {
		t.Fatalf("firm goal reminder must come first, got %+v", picked)
	}
}

func TestOpenRequestsReminderAndWithOpenRequestsReminder(t *testing.T) {
	t.Parallel()

	if rem := OpenRequestsReminder(nil); rem != nil {
		t.Fatalf("expected nil for empty openIDs, got %+v", rem)
	}

	single := OpenRequestsReminder([]int64{42})
	if single == nil || single.Rule != ConductRuleOpenRequests {
		t.Fatalf("single reminder = %+v, want rule %q", single, ConductRuleOpenRequests)
	}
	if !strings.Contains(single.Line, "#42") || !strings.Contains(single.Line, "--reply-to 42") {
		t.Fatalf("single reminder line = %q", single.Line)
	}

	many := OpenRequestsReminder([]int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12})
	if many == nil || !strings.Contains(many.Line, "(+2 more)") || !strings.Contains(many.Line, "#10") {
		t.Fatalf("many reminder line = %q", many.Line)
	}

	base := []ConductReminder{{Rule: ConductRuleTooLong, Line: "too long"}}
	combined := WithOpenRequestsReminder(base, []int64{55, 66})
	if len(combined) != 2 || combined[0].Rule != ConductRuleTooLong || combined[1].Rule != ConductRuleOpenRequests {
		t.Fatalf("WithOpenRequestsReminder = %+v, want [too_long open_requests]", combined)
	}
	if !strings.Contains(combined[1].Line, "#55") || !strings.Contains(combined[1].Line, "#66") {
		t.Fatalf("combined open_requests line = %q", combined[1].Line)
	}
	unchanged := WithOpenRequestsReminder(base, nil)
	if len(unchanged) != 1 || unchanged[0].Rule != ConductRuleTooLong {
		t.Fatalf("WithOpenRequestsReminder(nil) = %+v, want unchanged", unchanged)
	}
}
