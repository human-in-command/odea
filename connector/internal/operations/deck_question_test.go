package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

func TestQuestionAndRecommendGoOnlyWithTheirActions(t *testing.T) {
	question := A{"question": grammar.Str("Which theme?")}
	recommend := A{"recommend": grammar.Int64(1)}
	for _, act := range []string{"new", "edit"} {
		if err := checkDocQuestionOptions(act, question); err != nil {
			t.Errorf("--question with %s: %v", act, err)
		}
	}
	for _, act := range []string{"add", "ready", "reply", "attach"} {
		if err := checkDocQuestionOptions(act, question); err == nil {
			t.Errorf("--question with %s: accepted", act)
		}
	}
	for _, act := range []string{"new", "add", "edit"} {
		if err := checkDocQuestionOptions(act, recommend); err != nil {
			t.Errorf("--recommend with %s: %v", act, err)
		}
	}
	for _, act := range []string{"ready", "reply", "attach"} {
		if err := checkDocQuestionOptions(act, recommend); err == nil {
			t.Errorf("--recommend with %s: accepted", act)
		}
	}
}

func TestCheckRecommendRefusesWhatThePanelCannotTake(t *testing.T) {
	two := []docChoice{{Key: "keep", Label: "Keep"}, {Key: "redo", Label: "Redo"}}
	n := func(v int64) *int64 { return &v }
	if err := checkRecommend(nil, nil, "odea doc add 1 2"); err != nil {
		t.Errorf("no --recommend: %v", err)
	}
	for _, v := range []int64{1, 2} {
		if err := checkRecommend(n(v), two, "odea doc add 1 2"); err != nil {
			t.Errorf("--recommend %d on two choices: %v", v, err)
		}
	}
	for _, v := range []int64{0, 3, -1} {
		if err := checkRecommend(n(v), two, "odea doc add 1 2"); err == nil {
			t.Errorf("--recommend %d on two choices: accepted", v)
		}
	}
	if err := checkRecommend(n(1), nil, "odea doc add 1 2"); err == nil {
		t.Error("--recommend without choices: accepted")
	}
}

func TestChoiceListMarksTheRecommendedChoice(t *testing.T) {
	b := &apiv3.BlockResponse{Choices: keepRedoResp()}
	if got := choiceListFor(b); got != "Keep | Redo*" {
		t.Errorf("no recommendation: %q", got)
	}
	first, second := 1, 2
	b.Recommended = &first
	if got := choiceListFor(b); got != "Keep (recommended) | Redo*" {
		t.Errorf("recommended 1: %q", got)
	}
	b.Recommended = &second
	if got := choiceListFor(b); got != "Keep | Redo (recommended)*" {
		t.Errorf("recommended 2: %q", got)
	}
}

func TestQuestionLineSaysWhenThereIsNone(t *testing.T) {
	d := &apiv3.DeckResponse{}
	if got := questionLine(d); got != "no question" {
		t.Errorf("no question: %q", got)
	}
	blank := "   "
	d.Question = &blank
	if got := questionLine(d); got != "no question" {
		t.Errorf("blank question: %q", got)
	}
	q := "Which theme ships?"
	d.Question = &q
	if got := questionLine(d); got != `Question: "Which theme ships?"` {
		t.Errorf("question: %q", got)
	}
}

func TestWarningLinesNameTheCommandThatFixesThem(t *testing.T) {
	lines := warningLines(nil, "42", "12", []apiv3.DeckWarning{
		{Code: apiv3.DeckWarningNoQuestion, Message: "This deck asks for decisions but has no question."},
	})
	if len(lines) != 2 || lines[0] != "warning: This deck asks for decisions but has no question." ||
		lines[1] != `  fix: odea doc edit 42 12 --question "…"` {
		t.Errorf("question warning: %q", lines)
	}
}

func TestUnrecommendedPanelsAreTheDecisionPanelsWithoutOne(t *testing.T) {
	one := 1
	recommended := imagePanel(1, 1, "a.png", "", keepRedoResp())
	recommended.Recommended = &one
	missing := imagePanel(2, 2, "b.png", "", keepRedoResp())
	decided := imagePanel(3, 3, "c.png", "", keepRedoResp())
	verdict, open := "keep", "to_review"
	decided.Status, missing.Status = &verdict, &open
	blocks := []apiv3.BlockResponse{recommended, missing, decided}
	d := &apiv3.DeckResponse{ID: 12, Blocks: &blocks}
	got := unrecommendedPanels(d)
	if len(got) != 1 || !strings.HasPrefix(got[0], "12.") || got[0] == "12.1" {
		t.Errorf("unrecommended panels: %q", got)
	}
}

func TestCheckQuestionEditStandsAlone(t *testing.T) {
	q := "Which theme ships?"
	n := int64(1)
	if err := checkQuestionEdit(&docEditRequest{thread: "42", deckID: "12", question: &q}); err != nil {
		t.Errorf("question alone: %v", err)
	}
	refused := map[string]*docEditRequest{
		"on a panel":  {thread: "42", deckID: "12", blockRef: "3", question: &q},
		"with text":   {thread: "42", deckID: "12", hasText: true, question: &q},
		"with a rec.": {thread: "42", deckID: "12", recommend: &n, question: &q},
	}
	for name, req := range refused {
		if err := checkQuestionEdit(req); err == nil {
			t.Errorf("--question %s: accepted", name)
		}
	}
}
