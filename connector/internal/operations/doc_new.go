package operations

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// The server makes the choice keys; this only reads the labels.
func parseDocChoices(raw string) ([]docChoice, error) {
	parts := strings.Split(raw, "|")
	if len(parts) < 2 || len(parts) > 4 {
		return nil, usage("--choices requires 2 to 4 entries separated by |",
			"--choices \"Keep|Redo*|Discard\" (the * marks a choice that sends the panel back to you)")
	}
	out := make([]docChoice, 0, len(parts))
	for _, p := range parts {
		label := strings.TrimSpace(p)
		resume := false
		if strings.HasSuffix(label, "*") {
			resume = true
			label = strings.TrimSpace(strings.TrimSuffix(label, "*"))
		}
		if label == "" || len([]rune(label)) > 40 {
			return nil, usage("each choice label must be 1 to 40 characters",
				"--choices \"Keep|Redo*|Discard\"")
		}
		out = append(out, docChoice{Label: label, Resume: resume})
	}
	return out, nil
}

type preReadFile struct {
	name    string
	caption string
	data    []byte
}

type createDeckRequest struct {
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Audience string  `json:"audience,omitempty"`
	Question *string `json:"question,omitempty"`
}

func preReadDocFiles(a A) ([]preReadFile, error) {
	files := argStringList(a, "file")
	if len(files) == 0 {
		return nil, nil
	}
	captions := argStringList(a, "caption")
	out := make([]preReadFile, 0, len(files))
	for i, path := range files {
		data, err := ReadFile(path, apiv3.AttachmentMaxBytes)
		if err != nil {
			return nil, err
		}
		capText := ""
		if i < len(captions) {
			capText = captions[i]
		}
		out = append(out, preReadFile{name: filepath.Base(path), caption: capText, data: data})
	}
	return out, nil
}

func (g *Operations) docNew(a A, rest []string, text *string) (Output, error) {
	if len(rest) < 2 || !isPositiveInt(rest[0]) {
		return Output{}, usage("doc new requires <thread> and \"<title>\"",
			"odea doc new <thread> \"Title\" [--section \"T\"] [--title \"C\"] [--file F [--caption L]]... [--choices \"A|B*|C\" [--recommend n]] [--question \"Q\"] [--each [--beside]] [--for agents] [--ready]")
	}
	thread := rest[0]
	title := strings.TrimSpace(strings.Join(rest[1:], " "))
	if title == "" {
		return Output{}, usage("doc new requires a non-empty title", "odea doc new "+thread+" \"Title\"")
	}
	panel, err := readPanelDeposit(a, text, "odea doc new "+thread+" \"Title\"")
	if err != nil {
		return Output{}, err
	}
	if panel.beside && (!panel.each || len(panel.files) < 2) {
		return Output{}, usage("--beside: the first panel of a document has no panel to stand beside",
			"drop --beside, then place the next panel beside this one")
	}
	audience := a.String("for")
	if audience == "agents" && panel.choices != nil {
		return Output{}, usage("--choices on a document for agents: only the human takes decisions",
			"drop --choices, or drop --for agents")
	}
	deliver := a.Bool("ready") && audience != "agents"
	if deliver && panel.empty() {
		return Output{}, usage("--ready delivers the document: it has no panel yet",
			"add its panels with odea doc add, then odea doc ready "+thread+" <n>")
	}
	if len(panel.files) > 0 && g.depositFile == nil {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	state := "draft"
	if audience == "agents" {
		state = "ready"
	}
	question, err := questionArg(a)
	if err != nil {
		return Output{}, err
	}
	body := createDeckRequest{Title: title, State: state, Audience: audience, Question: question}
	var r apiv3.DeckWrittenResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks", body, &r)
	if err != nil {
		return Output{}, err
	}
	docID := strconv.FormatInt(r.ID, 10)
	added, err := g.depositPanels(thread, docID, panel)
	if err != nil {
		return Output{}, err
	}
	warnings := r.Warnings
	if added.warnings != nil {
		warnings = added.warnings
	}
	if deliver {
		// The question is delivered only once its panels exist: the thread then announces what it really asks.
		var ready apiv3.DeckReadyResponse
		if _, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+docID+"/ready",
			docReadyRequest{Withdraw: false, CheckWriting: true}, &ready); err != nil {
			return Output{}, g.draftRefusal(err, thread, docID)
		}
		state = "ready"
		warnings = ready.Warnings
	}
	line := "ok doc #" + docID + " \"" + OneLine(r.Title, 100) + "\" · " + state
	if len(added.labels) > 0 {
		line += " · added " + strings.Join(added.labels, ", ")
	}
	line += " · thread " + thread
	return Output{Text: g.seenWith(line, thread, docID, false, warnings), Raw: raw}, nil
}

func (g *Operations) docAdd(a A, rest []string, text *string) (Output, error) {
	if len(rest) != 2 || !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
		return Output{}, usage("doc add requires <thread> <n>, and the text on standard input",
			"odea doc add <thread> <n> [--section \"T\"] [--title \"C\"] [--file F [--caption L]]... [--choices \"A|B*|C\"] [--each] [--beside] | --list <file>")
	}
	thread, docID := rest[0], rest[1]
	if a.Has("list") {
		return g.docAddList(a, thread, docID, text)
	}
	panel, err := readPanelDeposit(a, text, "odea doc add "+thread+" "+docID)
	if err != nil {
		return Output{}, err
	}
	if panel.empty() {
		return Output{}, usage("doc add requires text on standard input, --file, or --section",
			"odea doc add "+thread+" "+docID+" --file a.png --caption \"…\"")
	}
	if len(panel.files) > 0 && g.depositFile == nil {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	added, err := g.depositPanels(thread, docID, panel)
	if err != nil {
		return Output{}, err
	}
	line := "ok added " + strings.Join(added.labels, ", ") + " to doc #" + docID
	if panel.toWrite {
		line = "ok announced " + strings.Join(added.labels, ", ") + " to write on doc #" + docID
	}
	if added.round > 0 {
		line += fmt.Sprintf(" · round %d", added.round)
	}
	line += " · thread " + thread
	out := Output{Text: g.seenWith(line, thread, docID, false, added.warnings)}
	if added.raw != nil {
		out.Raw = added.raw
	}
	return out, nil
}
