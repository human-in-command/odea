package shared

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type conductEventSink struct {
	ports.ConductRepository
	events []domain.ConductEventRecord
}

func (s *conductEventSink) RecordConductEvent(_ context.Context, ev domain.ConductEventRecord) error {
	s.events = append(s.events, ev)
	return nil
}

// The golden file was written from the free maps recorded before the details
// were typed: a line that no longer matches changes what is stored.
func TestConductEventsKeepTheirStoredDetails(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorSession, AgentID: 1, SessionID: 2, UserID: 3}
	sink := &conductEventSink{}
	var out strings.Builder
	record := func(name string, run func()) {
		sink.events = nil
		run()
		for _, ev := range sink.events {
			raw, err := json.Marshal(ev.Meta)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&out, "%s\t%s\t%s\n", name, ev.Rule, raw)
		}
	}
	blocked := domain.Conflict(apiv3.CodeNotReceived, "why", "what")
	for name, action := range map[string]string{"blocked": "post_message"} {
		record(name, func() { RecordConductGuardrailBlock(ctx, sink, nil, actor, 4, nil, action, now, blocked) })
	}
	record("blocked_without_action", func() { RecordConductGuardrailBlock(ctx, sink, nil, actor, 4, nil, "", now, blocked) })

	gap, prev := 0, 0
	post := func(name string, c PostConductCapture) {
		c.Evaluated, c.Kind = true, "message"
		record(name, func() { RecordPostMessageConduct(ctx, sink, nil, c, now) })
	}
	post("too_long", PostConductCapture{WinnerRule: domain.ConductRuleTooLong})
	post("too_long_masked", PostConductCapture{WinnerRule: domain.ConductRuleTooLong, ContentLen: 9,
		AlsoTriggered: domain.AlsoTriggeredConductRules("", &domain.ConductReminder{Rule: domain.ConductRuleBurst})})
	post("thin_question", PostConductCapture{WinnerRule: domain.ConductRuleQuestionTooThin})
	post("open_question", PostConductCapture{WinnerRule: domain.ConductRuleOpenQuestion, ContentLen: 5, HasOptions: true, OpenQuestion: true})
	post("journal", PostConductCapture{WinnerRule: domain.ConductRuleJournal})
	post("journal_gap", PostConductCapture{WinnerRule: domain.ConductRuleJournal, Run: 4, IsQuestionForHuman: true, GapSec: &gap})
	post("burst", PostConductCapture{WinnerRule: domain.ConductRuleBurst})
	post("burst_full", PostConductCapture{WinnerRule: domain.ConductRuleBurst, GapSec: &gap, PrevChars: &prev, PendingDeliveryTotal: 2})
	post("goal_stale", PostConductCapture{WinnerRule: domain.ConductRuleGoalStale, ContentLen: 9})

	record("volatile_goal", func() {
		RecordGoalConduct(ctx, sink, nil, 4, "✅ done", false, "create_thread", nil, nil, nil, now)
	})
	record("handoff_missing_sections", func() {
		RecordHandoffNoteConduct(ctx, sink, nil, "nothing", 1, 2, nil, now)
	})

	want, err := os.ReadFile("testdata/conduct_events.golden")
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Errorf("conduct events differ, got:\n%s", out.String())
	}
}
