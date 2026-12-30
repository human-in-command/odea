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

func (g *Operations) docAddList(args A, thread, docID string, text *string) (Output, error) {
	list := args.String("list")
	again := "odea doc add " + thread + " " + docID + " --list " + list
	if err := checkDocListOptions(args, text); err != nil {
		return Output{}, err
	}
	entries, err := readDocList(list, again)
	if err != nil {
		return Output{}, err
	}
	if len(entries) == 0 {
		return Output{}, usage("the list has no panel: its array is empty", docListExample)
	}
	if g.depositFile == nil && slices.ContainsFunc(entries, func(entry docListEntry) bool { return len(entry.panel.files) > 0 }) {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	var deck apiv3.DeckDetailResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+docID, &deck); err != nil {
		return Output{}, err
	}
	present := livingBlocks(&deck.DeckResponse)
	var last depositedPanels
	added, skipped, cursor := 0, 0, 0
	for _, entry := range entries {
		tokens := panelTokens(entry.panel)
		start, length, found := findPanelRun(tokens, present, cursor)
		if found && length == len(tokens) {
			cursor = start + length
			skipped++
			continue
		}
		todo := entry.panel
		if found {
			todo = unwrittenPanel(entry.panel, tokens, present[start:start+length])
		}
		done, err := g.depositPanels(thread, docID, todo)
		if err != nil {
			return Output{}, docListStopped(entry.number, len(entries), added, skipped, err)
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

func checkDocListOptions(args A, text *string) error {
	for _, k := range []string{"file", "caption", "section", "title", "choices", "recommend"} {
		if args.Has(k) {
			return docListExclusive(k)
		}
	}
	for _, k := range []string{"each", "beside", "below"} {
		if args.Bool(k) {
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
		number := i + 1
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(item, &fields); err != nil || fields == nil {
			return nil, usage(fmt.Sprintf("entry %d: a panel is a JSON object", number), docListExample)
		}
		panel, err := docListPanel(number, fields, dir, again)
		if err != nil {
			return nil, err
		}
		entries = append(entries, docListEntry{number: number, panel: panel})
	}
	return entries, nil
}

type docListFields struct {
	section, title, text, choices string
	files, captions               []string
}

func docListPanel(number int, fields map[string]json.RawMessage, dir, again string) (panelDeposit, error) {
	decoded, err := decodeDocListEntry(number, fields)
	if err != nil {
		return panelDeposit{}, err
	}
	if err := checkDocListEntry(number, decoded); err != nil {
		return panelDeposit{}, err
	}
	panel, err := readPanelDeposit(docListArgs(decoded, dir), &decoded.text, again)
	if err != nil {
		return panelDeposit{}, docListFieldErr(number, "file", err)
	}
	return panel, nil
}

func decodeDocListEntry(number int, fields map[string]json.RawMessage) (docListFields, error) {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(docListKeys, key) {
			return docListFields{}, usage(fmt.Sprintf("entry %d: unknown field %q", number, key),
				"the fields of an entry are "+strings.Join(docListKeys, ", "))
		}
	}
	var result docListFields
	for _, f := range []struct {
		name string
		dst  *string
	}{{"section", &result.section}, {"title", &result.title}, {"text", &result.text}, {"choices", &result.choices}} {
		if err := decodeDocListText(number, fields, f.name, f.dst); err != nil {
			return docListFields{}, err
		}
	}
	files, err := decodeDocListStrings(number, fields, "file")
	if err != nil {
		return docListFields{}, err
	}
	captions, err := decodeDocListStrings(number, fields, "caption")
	if err != nil {
		return docListFields{}, err
	}
	for _, f := range files {
		if strings.TrimSpace(f) == "" {
			return docListFields{}, usage(fmt.Sprintf("entry %d, field \"file\": a path is expected", number), docListExample)
		}
	}
	if len(captions) > len(files) {
		return docListFields{}, usage(fmt.Sprintf("entry %d, field \"caption\": %d captions for %d files", number, len(captions), len(files)),
			"one caption per file, in the same order, or none")
	}
	result.files, result.captions = files, captions
	return result, nil
}

func checkDocListEntry(number int, decoded docListFields) error {
	hasContents := strings.TrimSpace(decoded.text) != "" || len(decoded.files) > 0
	choicesGiven := docListChoicesGiven(decoded.choices)
	if choicesGiven {
		if _, err := parseDocChoices(decoded.choices); err != nil {
			return docListFieldErr(number, "choices", err)
		}
	}
	switch {
	case decoded.title != "" && !hasContents:
		return usage(fmt.Sprintf("entry %d, field \"title\": a title names a panel: it needs text or a file", number),
			"put the text or a file in the entry, or use section for a chapter heading")
	case choicesGiven && !hasContents:
		return usage(fmt.Sprintf("entry %d, field \"choices\": choices need something to decide on: text or a file", number),
			"put the text or a file in the entry")
	case decoded.section == "" && !hasContents:
		return usage(fmt.Sprintf("entry %d: a panel needs text or a file, or a section", number), docListExample)
	}
	return nil
}

func docListChoicesGiven(choices string) bool {
	c := strings.TrimSpace(choices)
	return c != "" && !strings.EqualFold(c, "none")
}

func docListArgs(decoded docListFields, dir string) grammar.Args {
	args := grammar.Args{}
	if decoded.section != "" {
		args.SetString("section", decoded.section)
	}
	if decoded.title != "" {
		args.SetString("title", decoded.title)
	}
	if docListChoicesGiven(decoded.choices) {
		args.SetString("choices", decoded.choices)
	}
	if len(decoded.files) > 0 {
		paths := make([]string, len(decoded.files))
		for i, f := range decoded.files {
			paths[i] = docListPath(dir, f)
		}
		args.Set("file", grammar.StrList(paths...))
	}
	if len(decoded.captions) > 0 {
		args.Set("caption", grammar.StrList(decoded.captions...))
	}
	return args
}

func decodeDocListText(number int, fields map[string]json.RawMessage, key string, dst *string) error {
	raw, ok := fields[key]
	if !ok || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return usage(fmt.Sprintf("entry %d, field %q: a text is expected", number, key), "odea help doc")
	}
	return nil
}

func decodeDocListStrings(number int, fields map[string]json.RawMessage, key string) ([]string, error) {
	raw, ok := fields[key]
	trimmed := bytes.TrimSpace(raw)
	if !ok || string(trimmed) == "null" {
		return nil, nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var out []string
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return nil, usage(fmt.Sprintf("entry %d, field %q: a text or an array of texts is expected", number, key), "odea help doc")
		}
		return out, nil
	}
	var one string
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return nil, usage(fmt.Sprintf("entry %d, field %q: a text or an array of texts is expected", number, key), "odea help doc")
	}
	return []string{one}, nil
}

func docListPath(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func docListFieldErr(number int, field string, err error) error {
	var refusal *local.LocalRefusal
	if errors.As(err, &refusal) {
		return &local.LocalRefusal{Code: refusal.Code,
			Why:      fmt.Sprintf("entry %d, field %q: %s", number, field, refusal.Why),
			WhatToDo: refusal.WhatToDo}
	}
	return usage(fmt.Sprintf("entry %d, field %q: %v", number, field, err), "odea help doc")
}

func docListStopped(number, total, added, skipped int, err error) error {
	return &local.LocalRefusal{Code: "list_stopped",
		Why: fmt.Sprintf("the list stopped at entry %d of %d, after %d added and %d already there: %v",
			number, total, added, skipped, err),
		WhatToDo: "run the same command again: the panels already in the document are skipped"}
}

func livingBlocks(deck *apiv3.DeckResponse) []apiv3.BlockResponse {
	var out []apiv3.BlockResponse
	for _, block := range deckBlocks(deck) {
		if !block.Archived {
			out = append(out, block)
		}
	}
	return out
}

func panelTokens(panel panelDeposit) []panelToken {
	var out []panelToken
	if panel.section != "" {
		out = append(out, panelToken{kind: tokenSection, text: panel.section})
	}
	if panel.text != "" {
		out = append(out, panelToken{kind: tokenText, text: panel.text})
	}
	for _, f := range panel.files {
		out = append(out, panelToken{kind: tokenFile, text: f.name, caption: f.caption})
	}
	return out
}

func (t panelToken) matches(block *apiv3.BlockResponse) bool {
	switch t.kind {
	case tokenSection:
		return block.Type == apiv3.BlockTypeSection &&
			(sameDocText(derefStr(block.Heading), t.text) || sameDocText(firstLine(derefStr(block.Content)), t.text))
	case tokenText:
		return block.Type == apiv3.BlockTypeText && sameDocText(derefStr(block.Content), t.text)
	}
	return block.Type == apiv3.BlockTypeAttachment && block.Attachment != nil &&
		sameDocText(block.Attachment.Name, t.text) && sameDocText(derefStr(block.Caption), t.caption)
}

func sameDocText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func matchingRun(tokens []panelToken, blocks []apiv3.BlockResponse) int {
	count := 0
	for count < len(tokens) && count < len(blocks) && tokens[count].matches(&blocks[count]) {
		count++
	}
	return count
}

// findPanelRun looks for the blocks of a panel from position from on: the position of its first block, how many
// of its blocks stand in a row there, and whether it was found. A run that stops at the end of the deck is a cut
// write: the rest of the panel is still to write.
func findPanelRun(tokens []panelToken, blocks []apiv3.BlockResponse, from int) (start, length int, found bool) {
	for start := from; start < len(blocks); start++ {
		run := matchingRun(tokens, blocks[start:])
		if run == len(tokens) || (run > 0 && start+run == len(blocks)) {
			return start, run, true
		}
	}
	return 0, 0, false
}

// unwrittenPanel is what is still to write of a panel whose first blocks are already in the deck: the files that
// join the panel opened by the first of them.
func unwrittenPanel(panel panelDeposit, tokens []panelToken, matched []apiv3.BlockResponse) panelDeposit {
	out := panel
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
	out.files = panel.files[files:]
	return out
}
