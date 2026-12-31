package shared

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// briefStores serves the reads of a brief; failing names the one that fails.
type briefStores struct{ failing string }

func (s briefStores) err(read string) error {
	if s.failing == read {
		return errors.New("boom")
	}
	return nil
}

func (s briefStores) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return []domain.HandoffThreadInventory{{ID: 7, Subject: "Lists",
		RequestsForMe: []domain.OpenRequestResume{{ID: 69, State: domain.WelcomeRequestStateInProgress, Author: "coord@box",
			At: time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC), Content: "Please:\n\n- sort the list\n- add a test"}},
		OpenCards: []domain.HandoffCardSummary{{MessageID: 70}}, CorrectedCards: []domain.HandoffCardSummary{{MessageID: 71}},
		OpenCardsUnread: s.failing == "open_cards", CorrectedCardsUnread: s.failing == "corrected_cards",
		Steps: []domain.ThreadStep{{ID: 1, Body: "Sort the list", Status: domain.ThreadStepStatusDone},
			{ID: 2, Body: "Add a test", Status: domain.ThreadStepStatusInProgress}},
	}}, s.err("threads")
}

func (s briefStores) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	return []domain.HandoffLaunchedSession{{ActionID: 5, Role: "Reviewer"}}, 0, s.err("launched")
}

func (s briefStores) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "Developer", "Fix the list.", s.err("original")
}

func (s briefStores) ResolveHandoffLastKnownNote(context.Context, int64) (string, time.Time, error) {
	return "Phase 2 state.", time.Date(2026, 12, 30, 8, 25, 0, 0, time.UTC), s.err("last_note")
}

func (s briefStores) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return false, s.err("team")
}

func briefOf(failing string, emergency bool, logs *bytes.Buffer) string {
	stores := briefStores{failing: failing}
	loaded := HandoffSources{
		Inventory: stores, Origin: stores, Team: stores,
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}.Load(context.Background(), HandoffPredecessor{SessionID: 1, AgentID: 2, Role: "role of the session"}, time.Time{})
	in := domain.HandoffInstructionInput{Requester: "Odea", OldSession: "agent@box#ab12", HandoffNote: "Next: finish the fix."}
	if emergency {
		in.EmergencyCause, in.FallbackCredit = domain.UnavailableCauseExhausted, true
	}
	return loaded.Instruction(in)
}

func TestHandoffBriefIsUnchangedWhenEverythingIsRead(t *testing.T) {
	t.Parallel()
	for file, emergency := range map[string]bool{"handoff_brief.golden": false, "handoff_brief_emergency.golden": true} {
		want, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var logs bytes.Buffer
		if got := briefOf("", emergency, &logs); got != string(want) || logs.Len() != 0 {
			t.Errorf("%s: brief or log changed:\n%s\n%s", file, got, logs.String())
		}
	}
}

func TestHandoffBriefNamesWhatCouldNotBeRead(t *testing.T) {
	t.Parallel()
	for failing, want := range map[string][]string{
		"threads":  {"threads at handoff could not be read", "`odea threads`", "`odea requests`"},
		"launched": {"spawned could not be read", "started by agent@box#ab12 with `odea pulse`"},
		"original": {"## Original role and brief\nThey could not be read", "ask in the relevant thread", "role of the session"},
		"team":     {domain.TeamSessionNotice},
	} {
		for _, emergency := range []bool{false, true} {
			var logs bytes.Buffer
			got := briefOf(failing, emergency, &logs)
			for _, w := range want {
				if !strings.Contains(got, w) {
					t.Errorf("%s (emergency %v): missing %q in:\n%s", failing, emergency, w, got)
				}
			}
			if len(got) > domain.LaunchInstructionMax {
				t.Errorf("%s: brief of %d bytes is over the cap", failing, len(got))
			}
			if n := strings.Count(logs.String(), "could not be read"); n != 1 {
				t.Errorf("%s: logged %d times:\n%s", failing, n, logs.String())
			}
		}
	}
	for failing, want := range map[string]string{
		"open_cards":      "Questions still waiting for the human could not be read in #7: check `odea read <thread>`",
		"corrected_cards": "Answers the human corrected could not be read in #7",
	} {
		if got := briefOf(failing, false, &bytes.Buffer{}); !strings.Contains(got, want) {
			t.Errorf("%s: missing %q in:\n%s", failing, want, got)
		}
	}
}

type fakeLaunchedInventory struct {
	launched []domain.HandoffLaunchedSession
}

func (f fakeLaunchedInventory) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (f fakeLaunchedInventory) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, int, error) {
	out := make([]domain.HandoffLaunchedSession, len(f.launched))
	copy(out, f.launched)
	return out, 0, nil
}

type fakePresenceStore struct {
	ports.PresenceStore
	presences map[int64]ports.SessionPresence
	err       error
}

func (f fakePresenceStore) GetPresences(_ context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[int64]ports.SessionPresence, len(sessionIDs))
	for _, id := range sessionIDs {
		if p, ok := f.presences[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func TestHandoffLaunchedSessionStatesFromPresence(t *testing.T) {
	t.Parallel()
	inTurnTrue := true
	inTurnFalse := false
	inv := fakeLaunchedInventory{
		launched: []domain.HandoffLaunchedSession{
			{ActionID: 1, SessionID: 101, Role: "w-inturn", Code: "c101", State: "idle"},
			{ActionID: 2, SessionID: 102, Role: "w-activity", Code: "c102", State: "idle"},
			{ActionID: 3, SessionID: 103, Role: "w-pulse", Code: "c103", State: "idle"},
			{ActionID: 4, SessionID: 104, Role: "idle-explicit", Code: "c104", State: "idle"},
			{ActionID: 5, SessionID: 105, Role: "idle-absent", Code: "c105", State: "idle"},
			{ActionID: 6, SessionID: 106, Role: "hibernated", Code: "c106", State: domain.HandoffStateHibernated},
			{ActionID: 7, SessionID: 107, Role: "unreachable", Code: "c107", State: "unreachable"},
			{ActionID: 8, SessionID: 0, Role: "pending", State: "pending"},
		},
	}
	presence := fakePresenceStore{
		presences: map[int64]ports.SessionPresence{
			101: {SessionID: 101, InTurn: &inTurnTrue},
			102: {SessionID: 102, ActivityState: "working"},
			103: {SessionID: 103, PulseState: "alive_busy"},
			104: {SessionID: 104, InTurn: &inTurnFalse, ActivityState: "idle", PulseState: "alive_idle"},
			106: {SessionID: 106, InTurn: &inTurnTrue},
			107: {SessionID: 107, InTurn: &inTurnFalse},
		},
	}

	var logs bytes.Buffer
	loaded := HandoffSources{
		Inventory: inv,
		Presence:  presence,
		Logger:    slog.New(slog.NewTextHandler(&logs, nil)),
	}.Load(context.Background(), HandoffPredecessor{SessionID: 1, AgentID: 2}, time.Time{})
	if logs.Len() != 0 {
		t.Fatalf("unexpected logs: %s", logs.String())
	}

	want := map[int64]string{
		1: "working",
		2: "working",
		3: "working",
		4: "idle",
		5: "idle",
		6: domain.HandoffStateHibernated,
		7: "unreachable",
		8: "pending",
	}
	for _, l := range loaded.launched {
		if got := l.State; got != want[l.ActionID] {
			t.Errorf("action %d (%s): state = %q, want %q", l.ActionID, l.Role, got, want[l.ActionID])
		}
	}

	// PresenceStore error must not fail the handoff and must preserve base states.
	logs.Reset()
	fallback := HandoffSources{
		Inventory: inv,
		Presence:  fakePresenceStore{err: errors.New("valkey down")},
		Logger:    slog.New(slog.NewTextHandler(&logs, nil)),
	}.Load(context.Background(), HandoffPredecessor{SessionID: 1, AgentID: 2}, time.Time{})
	if fallback.unread.Launched {
		t.Fatal("presence store error must not mark launched as unread")
	}
	if !strings.Contains(logs.String(), "child session presence could not be read") {
		t.Fatalf("expected warning log on presence error, got %q", logs.String())
	}
	for _, l := range fallback.launched {
		if l.ActionID == 1 && l.State != "idle" {
			t.Errorf("expected base state idle on presence error, got %q", l.State)
		}
	}
}

func TestEmergencyBriefCarriesTheLastKnownNoteUnlessItCannotBeRead(t *testing.T) {
	t.Parallel()
	for failing, read := range map[string]bool{"": true, "last_note": false} {
		var logs bytes.Buffer
		stores := briefStores{failing: failing}
		got := HandoffSources{Origin: stores, LastNote: stores, Logger: slog.New(slog.NewTextHandler(&logs, nil))}.
			Load(context.Background(), HandoffPredecessor{SessionID: 1}, time.Time{}).
			Instruction(domain.HandoffInstructionInput{EmergencyCause: domain.UnavailableCauseExhausted, FallbackCredit: true})

		if strings.Contains(got, "recorded 2026-12-30 08:25 UTC") != read || strings.Contains(got, "Phase 2 state.") != read {
			t.Errorf("failing %q: unexpected brief:\n%s", failing, got)
		}
		if strings.Contains(got, "## Original brief from the initial launch") == read {
			t.Errorf("failing %q: the brief stands in only without a note:\n%s", failing, got)
		}
		if strings.Contains(logs.String(), "last_handoff_note") == read {
			t.Errorf("failing %q: log:\n%s", failing, logs.String())
		}
	}
}
