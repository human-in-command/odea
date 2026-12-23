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
		OpenCards: []domain.HandoffCardSummary{{MessageID: 70}}, CorrectedCards: []domain.HandoffCardSummary{{MessageID: 71}},
		OpenCardsUnread: s.failing == "open_cards", CorrectedCardsUnread: s.failing == "corrected_cards",
	}}, s.err("threads")
}

func (s briefStores) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, error) {
	return []domain.HandoffLaunchedSession{{ActionID: 5, Role: "Reviewer"}}, s.err("launched")
}

func (s briefStores) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "Developer", "Fix the list.", s.err("original")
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
