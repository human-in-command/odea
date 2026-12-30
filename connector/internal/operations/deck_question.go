package operations

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

// questionArg reads --question: one line, nil when the call does not give one.
func questionArg(a A) (*string, error) {
	if !a.Has("question") {
		return nil, nil
	}
	q := strings.TrimSpace(a.String("question"))
	if q == "" || strings.ContainsAny(q, "\r\n") {
		return nil, usage("--question takes one line of text",
			"odea doc edit <thread> <n> --question \"Which option do you choose?\"")
	}
	if utf8.RuneCountInString(q) > apiv3.DeckQuestionMaxLen {
		return nil, usage(fmt.Sprintf("--question: %d characters at most (got %d)", apiv3.DeckQuestionMaxLen, utf8.RuneCountInString(q)),
			"shorten the question to one line")
	}
	return &q, nil
}

// editedQuestionArg is --question on doc edit, where an empty value removes the
// deck's question: it is returned as "".
func editedQuestionArg(a A) (*string, error) {
	if a.Has("question") && strings.TrimSpace(a.String("question")) == "" {
		return new(string), nil
	}
	return questionArg(a)
}

// checkRecommend refuses a --recommend the panel cannot take: without choices, or
// out of their range. `again` is the command to retry, without its options.
func checkRecommend(n *int64, choices []docChoice, again string) error {
	if n == nil {
		return nil
	}
	if choices == nil {
		return usage("--recommend needs --choices: the recommended choice is one of the panel's choices",
			again+" --choices \"Keep|Redo*\" --recommend 1")
	}
	if *n < 1 || *n > int64(len(choices)) {
		return usage(fmt.Sprintf("--recommend %d: the panel has %d choice(s), numbered from 1", *n, len(choices)),
			"use a number from 1 to "+strconv.Itoa(len(choices)))
	}
	return nil
}

// checkQuestionEdit: --question names the document, so it goes alone, on the
// document's number, not on one of its panels.
func checkQuestionEdit(req *docEditRequest) error {
	if req.blockRef != "" {
		return usage("--question names the document, not one of its panels",
			"odea doc edit "+req.thread+" "+req.deckID+" --question \"…\"")
	}
	if req.hasText || req.hasCaption || req.hasFile || req.hasChoices || req.beside || req.below || req.recommend != nil {
		return usage("--question is alone in its call: it changes the document, not its panels",
			"odea doc edit "+req.thread+" "+req.deckID+" --question \"…\", and the panel in another call")
	}
	return nil
}

// checkDocQuestionOptions refuses --question and --recommend on an action that
// would ignore them: the options are shared by the whole command.
func checkDocQuestionOptions(act string, a A) error {
	if a.Has("question") && act != "new" && act != "edit" {
		return usage("--question goes with doc new, or with doc edit <thread> <deck>",
			"odea doc edit <thread> <deck> --question \"…\"")
	}
	if a.Has("list") && act != "add" {
		return usage("--list goes with doc add: the panels of a JSON file",
			"odea doc add <thread> <n> --list <file>")
	}
	if a.Has("recommend") && act != "new" && act != "add" && act != "edit" {
		return usage("--recommend goes with doc new, doc add or doc edit: on the choices of a panel",
			"odea doc add <thread> <deck> --choices \"A|B\" --recommend 1")
	}
	return nil
}

// deckQuestionRequest: a null question removes it.
type deckQuestionRequest struct {
	Question *string `json:"question"`
}

// docEditQuestion sets the question of a document, or removes it when empty:
// odea doc edit <thread> <n> --question "…".
func (g *Operations) docEditQuestion(thread, deckID, question string) (Output, error) {
	var r apiv3.DeckWrittenResponse
	raw, err := g.sendTyped("PATCH", "/api/v3/threads/"+thread+"/decks/"+deckID, deckQuestionRequest{Question: optStrPtr(question)}, &r)
	if err != nil {
		return Output{}, err
	}
	line := "ok doc #" + deckID + " question set · thread " + thread
	if question == "" {
		line = "ok doc #" + deckID + " question removed · thread " + thread
	}
	return Output{Text: g.seenWith(line, thread, deckID, false, r.Warnings), Raw: raw}, nil
}

// recommendBlock sets the recommended choice of a block the server has just written:
// a file cannot carry it with it, so it is set on the block after.
func (g *Operations) recommendBlock(thread string, b apiv3.BlockResponse, n int64, d *depositedPanels) error {
	var r apiv3.BlockEditedResponse
	raw, err := g.sendTyped("PATCH", "/api/v3/threads/"+thread+"/blocks/"+strconv.FormatInt(b.ID, 10),
		blockEditRequest{Version: int64(b.Version), Recommended: &n}, &r)
	if err != nil {
		return err
	}
	d.raw = raw
	d.setWarnings(r.Warnings)
	return nil
}

// setWarnings keeps the warnings of an answer that carries them; an answer without
// the field (nil) leaves the last ones.
func (d *depositedPanels) setWarnings(w []apiv3.DeckWarning) {
	if w != nil {
		d.warnings = w
	}
}

// questionLine: the question kept on the document, said as not shown to the human;
// "" when the document has none.
func questionLine(d *apiv3.DeckResponse) string {
	if d.Question == nil || strings.TrimSpace(*d.Question) == "" {
		return ""
	}
	return "Question (kept, not shown to the human): \"" + OneLine(*d.Question, apiv3.DeckQuestionMaxLen) + "\""
}

// choiceListFor: the choices of a panel as --choices takes them, the recommended one marked.
func choiceListFor(b *apiv3.BlockResponse) string {
	var l []string
	for i, c := range b.Choices {
		label := c.Label
		if b.Recommended != nil && *b.Recommended == i+1 {
			label += " (recommended)"
		}
		if c.Resume {
			label += "*"
		}
		l = append(l, label)
	}
	return strings.Join(l, " | ")
}
