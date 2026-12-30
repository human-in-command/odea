package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

const maxDocListBytes = 4 << 20

const docListExample = `[{"section": "Palettes", "title": "Option A", "text": "…", "file": "a.png", "caption": "Warm", "choices": "Keep|Redo*"}]`

var docListKeys = []string{"section", "title", "text", "file", "caption", "choices"}

type docListEntry struct {
	number int
	panel  panelDeposit
}

type panelTokenKind int

const (
	tokenSection panelTokenKind = iota
	tokenText
	tokenFile
)

// panelToken is one block a panel is made of, as the deck shows it.
type panelToken struct {
	kind    panelTokenKind
	text    string
	caption string
}

func (g *Operations) docAddList(a A, thread, docID string, text *string) (Output, error) {
	list := a.String("list")
	again := "odea doc add " + thread + " " + docID + " --list " + list
	if err := checkDocListOptions(a, text); err != nil {
		return Output{}, err
	}
	entries, err := readDocList(list, again)
	if err != nil {
		return Output{}, err
	}
	if len(entries) == 0 {
		return Output{}, usage("the list has no panel: its array is empty", docListExample)
	}
	if g.depositFile == nil && slices.ContainsFunc(entries, func(e docListEntry) bool { return len(e.panel.files) > 0 }) {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	var deck apiv3.DeckDetailResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+docID, &deck); err != nil {
		return Output{}, err
	}
	present := livingBlocks(&deck.DeckResponse)
	var last depositedPanels
	added, skipped, cursor := 0, 0, 0
	for _, e := range entries {
		tokens := panelTokens(e.panel)
		at, n, found := findPanelRun(tokens, present, cursor)
		if found && n == len(tokens) {
			cursor = at + n
			skipped++
			continue
		}
		todo := e.panel
		if found {
			todo = unwrittenPanel(e.panel, tokens, present[at:at+n])
		}
		done, err := g.depositPanels(thread, docID, todo)
		if err != nil {
			return Output{}, docListStopped(e.number, len(entries), added, skipped, err)
		}
		added++
		cursor = len(present)
		if done.raw != nil {
			last.raw = done.raw
		}
		if done.round > 0 {
			last.round = done.round
		}
		if done.warnings != nil {
			last.warnings = done.warnings
		}
	}
	line := fmt.Sprintf("ok list: %d added, %d already there", added, skipped)
	if last.round > 0 {
		line += fmt.Sprintf(" · round %d", last.round)
	}
	line += " · doc #" + docID + " · thread " + thread
	return Output{Text: g.seenWith(line, thread, docID, false, last.warnings), Raw: last.raw}, nil
}

func checkDocListOptions(a A, text *string) error {
	for _, k := range []string{"file", "caption", "section", "title", "choices", "recommend"} {
		if a.Has(k) {
			return docListExclusive(k)
		}
	}
	for _, k := range []string{"each", "beside", "below"} {
		if a.Bool(k) {
			return docListExclusive(k)
		}
	}
	if text != nil && strings.TrimSpace(*text) != "" {
		return usage("--list takes its panels from the file: the text on standard input is not read",
			"put each text in the \"text\" field of its entry")
	}
	return nil
}

func docListExclusive(flag string) error {
	return usage("--"+flag+" goes with one panel: with --list, each entry of the file holds its own",
		"odea doc add <thread> <n> --list <file>, the panels in the file")
}

func readDocList(list, again string) ([]docListEntry, error) {
	data, err := ReadFile(list, maxDocListBytes)
	if err != nil {
		return nil, err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, usage("--list needs a JSON array of panels: "+err.Error(), docListExample)
	}
	dir := filepath.Dir(list)
	entries := make([]docListEntry, 0, len(items))
	for i, item := range items {
		n := i + 1
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(item, &fields); err != nil || fields == nil {
			return nil, usage(fmt.Sprintf("entry %d: a panel is a JSON object", n), docListExample)
		}
		panel, err := docListPanel(n, fields, dir, again)
		if err != nil {
			return nil, err
		}
		entries = append(entries, docListEntry{number: n, panel: panel})
	}
	return entries, nil
}

type docListFields struct {
	section, title, text, choices string
	files, captions               []string
}

func docListPanel(n int, fields map[string]json.RawMessage, dir, again string) (panelDeposit, error) {
	e, err := decodeDocListEntry(n, fields)
	if err != nil {
		return panelDeposit{}, err
	}
	if err := checkDocListEntry(n, e); err != nil {
		return panelDeposit{}, err
	}
	panel, err := readPanelDeposit(docListArgs(e, dir), &e.text, again)
	if err != nil {
		return panelDeposit{}, docListFieldErr(n, "file", err)
	}
	return panel, nil
}

func decodeDocListEntry(n int, fields map[string]json.RawMessage) (docListFields, error) {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(docListKeys, key) {
			return docListFields{}, usage(fmt.Sprintf("entry %d: unknown field %q", n, key),
				"the fields of an entry are "+strings.Join(docListKeys, ", "))
		}
	}
	var e docListFields
	for _, f := range []struct {
		name string
		dst  *string
	}{{"section", &e.section}, {"title", &e.title}, {"text", &e.text}, {"choices", &e.choices}} {
		if err := decodeDocListText(n, fields, f.name, f.dst); err != nil {
			return docListFields{}, err
		}
	}
	files, err := decodeDocListStrings(n, fields, "file")
	if err != nil {
		return docListFields{}, err
	}
	captions, err := decodeDocListStrings(n, fields, "caption")
	if err != nil {
		return docListFields{}, err
	}
	for _, f := range files {
		if strings.TrimSpace(f) == "" {
			return docListFields{}, usage(fmt.Sprintf("entry %d, field \"file\": a path is expected", n), docListExample)
		}
	}
	if len(captions) > len(files) {
		return docListFields{}, usage(fmt.Sprintf("entry %d, field \"caption\": %d captions for %d files", n, len(captions), len(files)),
			"one caption per file, in the same order, or none")
	}
	e.files, e.captions = files, captions
	return e, nil
}

func checkDocListEntry(n int, e docListFields) error {
	hasContents := strings.TrimSpace(e.text) != "" || len(e.files) > 0
	choicesGiven := docListChoicesGiven(e.choices)
	if choicesGiven {
		if _, err := parseDocChoices(e.choices); err != nil {
			return docListFieldErr(n, "choices", err)
		}
	}
	switch {
	case e.title != "" && !hasContents:
		return usage(fmt.Sprintf("entry %d, field \"title\": a title names a panel: it needs text or a file", n),
			"put the text or a file in the entry, or use section for a chapter heading")
	case choicesGiven && !hasContents:
		return usage(fmt.Sprintf("entry %d, field \"choices\": choices need something to decide on: text or a file", n),
			"put the text or a file in the entry")
	case e.section == "" && !hasContents:
		return usage(fmt.Sprintf("entry %d: a panel needs text or a file, or a section", n), docListExample)
	}
	return nil
}

func docListChoicesGiven(choices string) bool {
	c := strings.TrimSpace(choices)
	return c != "" && !strings.EqualFold(c, "none")
}

func docListArgs(e docListFields, dir string) grammar.Args {
	args := grammar.Args{}
	if e.section != "" {
		args.SetString("section", e.section)
	}
	if e.title != "" {
		args.SetString("title", e.title)
	}
	if docListChoicesGiven(e.choices) {
		args.SetString("choices", e.choices)
	}
	if len(e.files) > 0 {
		paths := make([]string, len(e.files))
		for i, f := range e.files {
			paths[i] = docListPath(dir, f)
		}
		args.Set("file", grammar.StrList(paths...))
	}
	if len(e.captions) > 0 {
		args.Set("caption", grammar.StrList(e.captions...))
	}
	return args
}

func decodeDocListText(n int, fields map[string]json.RawMessage, key string, dst *string) error {
	raw, ok := fields[key]
	if !ok || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return usage(fmt.Sprintf("entry %d, field %q: a text is expected", n, key), "odea help doc")
	}
	return nil
}

func decodeDocListStrings(n int, fields map[string]json.RawMessage, key string) ([]string, error) {
	raw, ok := fields[key]
	trimmed := bytes.TrimSpace(raw)
	if !ok || string(trimmed) == "null" {
		return nil, nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var out []string
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return nil, usage(fmt.Sprintf("entry %d, field %q: a text or an array of texts is expected", n, key), "odea help doc")
		}
		return out, nil
	}
	var one string
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return nil, usage(fmt.Sprintf("entry %d, field %q: a text or an array of texts is expected", n, key), "odea help doc")
	}
	return []string{one}, nil
}

func docListPath(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func docListFieldErr(n int, field string, err error) error {
	var refusal *local.LocalRefusal
	if errors.As(err, &refusal) {
		return &local.LocalRefusal{Code: refusal.Code,
			Why:      fmt.Sprintf("entry %d, field %q: %s", n, field, refusal.Why),
			WhatToDo: refusal.WhatToDo}
	}
	return usage(fmt.Sprintf("entry %d, field %q: %v", n, field, err), "odea help doc")
}

func docListStopped(number, total, added, skipped int, err error) error {
	return &local.LocalRefusal{Code: "list_stopped",
		Why: fmt.Sprintf("the list stopped at entry %d of %d, after %d added and %d already there: %v",
			number, total, added, skipped, err),
		WhatToDo: "run the same command again: the panels already in the document are skipped"}
}

func livingBlocks(d *apiv3.DeckResponse) []apiv3.BlockResponse {
	var out []apiv3.BlockResponse
	for _, b := range deckBlocks(d) {
		if !b.Archived {
			out = append(out, b)
		}
	}
	return out
}

func panelTokens(p panelDeposit) []panelToken {
	var out []panelToken
	if p.section != "" {
		out = append(out, panelToken{kind: tokenSection, text: p.section})
	}
	if p.text != "" {
		out = append(out, panelToken{kind: tokenText, text: p.text})
	}
	for _, f := range p.files {
		out = append(out, panelToken{kind: tokenFile, text: f.name, caption: f.caption})
	}
	return out
}

func (t panelToken) matches(b *apiv3.BlockResponse) bool {
	switch t.kind {
	case tokenSection:
		return b.Type == apiv3.BlockTypeSection &&
			(sameDocText(derefStr(b.Heading), t.text) || sameDocText(firstLine(derefStr(b.Content)), t.text))
	case tokenText:
		return b.Type == apiv3.BlockTypeText && sameDocText(derefStr(b.Content), t.text)
	}
	return b.Type == apiv3.BlockTypeAttachment && b.Attachment != nil &&
		sameDocText(b.Attachment.Name, t.text) && sameDocText(derefStr(b.Caption), t.caption)
}

func sameDocText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func matchingRun(tokens []panelToken, blocks []apiv3.BlockResponse) int {
	n := 0
	for n < len(tokens) && n < len(blocks) && tokens[n].matches(&blocks[n]) {
		n++
	}
	return n
}

// findPanelRun looks for the blocks of a panel from position from on: the position of its first block, how many
// of its blocks stand in a row there, and whether it was found. A run that stops at the end of the deck is a cut
// write: the rest of the panel is still to write.
func findPanelRun(tokens []panelToken, blocks []apiv3.BlockResponse, from int) (at, n int, found bool) {
	for at := from; at < len(blocks); at++ {
		n := matchingRun(tokens, blocks[at:])
		if n == len(tokens) || (n > 0 && at+n == len(blocks)) {
			return at, n, true
		}
	}
	return 0, 0, false
}

// unwrittenPanel is what is still to write of a panel whose first blocks are already in the deck: the files that
// join the panel opened by the first of them.
func unwrittenPanel(p panelDeposit, tokens []panelToken, matched []apiv3.BlockResponse) panelDeposit {
	out := p
	out.into = ""
	files := 0
	for i, t := range tokens[:len(matched)] {
		id := strconv.FormatInt(matched[i].ID, 10)
		switch t.kind {
		case tokenSection:
			out.section = ""
		case tokenText:
			out.text = ""
			out.into = id
		default:
			if out.into == "" {
				out.into = id
			}
			files++
		}
	}
	out.files = p.files[files:]
	return out
}
