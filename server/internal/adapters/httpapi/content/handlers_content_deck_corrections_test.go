package content

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestTheFeedbackNamesEachCorrectedPanelAndHowToReadTheChange(t *testing.T) {
	t.Parallel()
	deck := domain.Deck{ID: 5, ThreadID: 10, Title: "Spec", Corrections: []domain.Correction{
		{BlockID: 3, FromVersion: 1, ToVersion: 2, Excerpt: "The plan"},
	}}
	head, event := buildDeckFeedbackMessage(10, deck, "Sam", nil, false)
	for _, want := range []string{"(1 correction)", "`#3` \"The plan\": v1 → v2", "`odea block read 10 3 --versions`"} {
		if !strings.Contains(head, want) {
			t.Errorf("message without %q:\n%s", want, head)
		}
	}
	if event.Summary != "1 correction" {
		t.Errorf("summary: %q", event.Summary)
	}
	if _, _, emit := BuildDeckReviewExitMessage(10, deck, "Sam", nil); !emit {
		t.Error("filing a corrected deck says nothing")
	}
}
