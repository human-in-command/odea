package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestPanelProgressOf(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { stamp := now.Add(-d); return &stamp }
	writer, other := int64(7), int64(8)
	held := func(since *time.Time) PanelClaim { return PanelClaim{SessionID: &writer, Since: since} }
	announced := held(ago(time.Minute))
	announced.AnnouncedAt = ago(time.Hour)
	ended := announced
	ended.SessionEnded = true

	cases := []struct {
		name  string
		block Block
		want  PanelProgress
	}{
		{"never announced nor taken", Block{}, apiv3.PanelWritten},
		{"announced", Block{Claim: PanelClaim{AnnouncedAt: ago(time.Hour)}}, apiv3.PanelToWrite},
		{"taken", Block{Claim: held(ago(time.Minute))}, apiv3.PanelWriting},
		{"announced and taken", Block{Claim: announced}, apiv3.PanelWriting},
		{"ended session, announced", Block{Claim: ended}, apiv3.PanelToWrite},
		{"ended session, written", Block{Claim: PanelClaim{SessionID: &writer, Since: ago(time.Minute), SessionEnded: true}}, apiv3.PanelWritten},
		{"just under the limit", Block{Claim: held(ago(PanelWritingTTL - time.Second))}, apiv3.PanelWriting},
		{"at the limit", Block{Claim: held(ago(PanelWritingTTL))}, apiv3.PanelWritten},
		{"expired claim, block written since", Block{Claim: held(ago(3 * time.Hour)), UpdatedSession: &writer, UpdatedAt: *ago(time.Hour)}, apiv3.PanelWritten},
		{"live claim, block written by another", Block{Claim: held(ago(time.Minute)), UpdatedSession: &other, UpdatedAt: *ago(time.Second)}, apiv3.PanelWriting},
	}
	for _, tc := range cases {
		if got := PanelProgressOf(tc.block, now); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
	taken := Block{Claim: held(ago(time.Minute))}
	if PanelHeldByOther(taken, writer, now) || !PanelHeldByOther(taken, other, now) {
		t.Error("only another session finds the panel held")
	}
}

func TestCheckToWrite(t *testing.T) {
	if ref := CheckToWrite("text", " ## Costs\n", false, false, false); ref != nil {
		t.Errorf("a title alone: %v", ref)
	}
	refused := map[string]*Refusal{
		"with text":    CheckToWrite("text", "## Costs\nSome", false, false, false),
		"no heading":   CheckToWrite("text", "Costs", false, false, false),
		"a section":    CheckToWrite("section", "## Costs", false, false, false),
		"with a file":  CheckToWrite("text", "## Costs", true, false, false),
		"with choices": CheckToWrite("text", "## Costs", false, true, false),
		"in a panel":   CheckToWrite("text", "## Costs", false, false, true),
	}
	for name, ref := range refused {
		if ref == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckTakeable(t *testing.T) {
	panel := int64(3)
	if CheckTakeable(Block{Type: "text"}) != nil || CheckTakeable(Block{Type: "attachment"}) != nil {
		t.Error("a text or a file opens a panel that can be taken")
	}
	if CheckTakeable(Block{Type: "text", PanelID: &panel}) == nil || CheckTakeable(Block{Type: "section"}) == nil {
		t.Error("a content and a section cannot be taken")
	}
}
