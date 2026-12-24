package operations

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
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

func TestQuestionLineSaysTheQuestionIsNotShown(t *testing.T) {
	d := &apiv3.DeckResponse{}
	if got := questionLine(d); got != "" {
		t.Errorf("no question: %q", got)
	}
	blank := "   "
	d.Question = &blank
	if got := questionLine(d); got != "" {
		t.Errorf("blank question: %q", got)
	}
	q := "Which theme ships?"
	d.Question = &q
	if got := questionLine(d); got != `Question (kept, not shown to the human): "Which theme ships?"` {
		t.Errorf("question: %q", got)
	}
}

func TestWarningLinesNameTheCommandThatFixesThem(t *testing.T) {
	lines := warningLines(nil, "42", "12", []apiv3.DeckWarning{
		{Code: apiv3.DeckWarningQuestionNotShown, Message: "The question is not shown."},
	})
	if len(lines) != 3 || lines[0] != "warning: The question is not shown." ||
		!strings.HasPrefix(lines[1], "  fix: odea doc edit 42 12.<n>, ") ||
		!strings.HasPrefix(lines[2], "  then: odea doc edit 42 12 --question= removes ") {
		t.Errorf("question warning: %q", lines)
	}
}

func TestUntitledPanelsAreFixedByTheKindOfTheirBlock(t *testing.T) {
	titled := imagePanel(1, 1, "a.png", "Keep it?", keepRedoResp())
	image := imagePanel(2, 2, "b.png", "", keepRedoResp())
	body := "Body"
	text := apiv3.BlockResponse{ID: 3, Position: 3, Type: apiv3.BlockTypeText, Content: &body, Choices: keepRedoResp()}
	blocks := []apiv3.BlockResponse{titled, image, text}
	decided := imagePanel(4, 4, "d.png", "", keepRedoResp())
	verdict := "keep"
	decided.Status = &verdict
	blocks = append(blocks, decided)
	got := untitledFixes(&apiv3.DeckResponse{ID: 12, Blocks: &blocks}, "42", "12")
	if len(got) != 2 {
		t.Fatalf("fixes: %q", got)
	}
	if got[0] != `  fix: odea doc edit 42 12.2 --caption "<its question>"` {
		t.Errorf("file panel: %q", got[0])
	}
	if !strings.HasPrefix(got[1], "  fix: odea doc edit 42 12.3, its text starting with") {
		t.Errorf("text panel: %q", got[1])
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

func TestEmptyQuestionOnEditRemovesIt(t *testing.T) {
	q, err := editedQuestionArg(A{"question": grammar.Str(" ")})
	if err != nil || q == nil || *q != "" {
		t.Fatalf("edit: got %v, %v; want an empty question", q, err)
	}
	if _, err := questionArg(A{"question": grammar.Str("")}); err == nil {
		t.Error("doc new takes no empty question")
	}
	if body, _ := json.Marshal(deckQuestionRequest{Question: nonEmpty(*q)}); string(body) != `{"question":null}` {
		t.Errorf("body = %s", body)
	}
}

func TestDocEditWithAnEmptyQuestionRemovesIt(t *testing.T) {
	var sent []string
	g := &Operations{call: v3fake.Call(t, func(method, path string, body any) (any, error) {
		if method != "PATCH" {
			return nil, errors.New("no deck to show")
		}
		raw, err := json.Marshal(body)
		sent = append(sent, method+" "+path+" "+string(raw))
		return v3fake.JSON(v3fake.ArchivedDeck(12, "Deck", "")), err
	})}
	out, err := g.docEdit(A{"question": grammar.Str("")}, []string{"42", "12"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != `PATCH /api/v3/threads/42/decks/12 {"question":null}` {
		t.Errorf("sent: %q", sent)
	}
	if !strings.HasPrefix(out.Text, "ok doc #12 question removed · thread 42") {
		t.Errorf("output: %q", out.Text)
	}
}
