// Panels of a deck: one `odea doc new` or `odea doc add` call writes one
// panel, a title, text and files together, with one set of choices or without
// any, and every write answers with what the human will see.
package operations

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// panelSummaryMax bounds the summary printed after a write.
const panelSummaryMax = 30

// maxPanelsPerRow: as many panels side by side as the server accepts.
const maxPanelsPerRow = 3

// panelDeposit is what one call writes in a deck.
type panelDeposit struct {
	section   string
	text      string // its title included; "" without text
	files     []preReadFile
	choices   []docChoice // nil without choices
	recommend *int64      // the recommended choice, 1-based; nil when none
	each      bool        // one panel per file, instead of one panel for all
	beside    bool        // one panel: beside the previous one; several: side by side
	into      string      // the block that already opens this panel: the files join it
}

func (p panelDeposit) empty() bool {
	return p.section == "" && p.contents() == 0
}

// contents: how many blocks the panel is made of.
func (p panelDeposit) contents() int {
	return panelContents(p.text, len(p.files))
}

// panelChoices reads --choices: given tells whether the option is there, and a
// nil list then means that the panel has no choice ("none").
func panelChoices(a A) (choices []docChoice, given bool, err error) {
	if !a.Has("choices") {
		return nil, false, nil
	}
	raw := strings.TrimSpace(a.String("choices"))
	if strings.EqualFold(raw, "none") {
		return nil, true, nil
	}
	choices, err = parseDocChoices(raw)
	return choices, true, err
}

// readPanelDeposit checks the options of one call and reads its files, before
// any request: a refused call leaves nothing behind. `again` is the command to
// retry, without its options.
func readPanelDeposit(a A, text *string, again string) (panelDeposit, error) {
	p := panelDeposit{section: a.String("section")}
	if text != nil && strings.TrimSpace(*text) != "" {
		p.text = *text
	}
	files := len(argStringList(a, "file"))
	title := OneLine(a.String("title"), 200)
	each := a.Bool("each")
	p.each = each
	choices, _, err := panelChoices(a)
	if err != nil {
		return panelDeposit{}, err
	}
	p.choices = choices
	p.recommend = argInt64Ptr(a, "recommend")
	if err := checkRecommend(p.recommend, choices, again); err != nil {
		return panelDeposit{}, err
	}
	p.beside = a.Bool("beside")
	contents := panelContents(p.text, files)
	switch {
	case a.Bool("below"):
		return panelDeposit{}, usage("--below goes with doc edit: a new panel is already below the previous one",
			"drop --below")
	case p.beside && contents == 0:
		return panelDeposit{}, usage("--beside places a panel: it needs text or --file",
			again+" --file b.png --choices \"Keep|Redo*\" --beside")
	case p.beside && !each && p.section != "":
		return panelDeposit{}, usage("--beside with --section: the first panel of a chapter has no panel to stand beside",
			"drop --beside, then place the next panel beside this one")
	case p.beside && each && contents > maxPanelsPerRow:
		return panelDeposit{}, usage("--beside: a row holds "+strconv.Itoa(maxPanelsPerRow)+" panels at most",
			"one call per row")
	case title != "" && contents == 0:
		return panelDeposit{}, usage("--title names a panel: it needs text or --file",
			again+" --title \"Option C\" --file c.png; for a chapter heading: --section")
	case each && title != "":
		return panelDeposit{}, usage("--each makes one panel per file: the title would belong to none of them",
			"use --caption for each file, or drop --each for one panel with all the files")
	case each && files == 0:
		return panelDeposit{}, usage("--each needs files: it makes one panel per --file",
			again+" --file a.png --file b.png --each --choices \"Keep|Redo*\"")
	case each && p.text != "":
		return panelDeposit{}, usage("--each makes one panel per file: the text would belong to none of them",
			"use --caption for each file, or write the text as its own panel in another call")
	case choices != nil && p.text == "" && files == 0:
		return panelDeposit{}, usage("--choices needs something to decide on: text or --file",
			"choices belong to a panel, not to the deck: "+again+" --file a.png --choices \"Keep|Redo*\"")
	}
	if title != "" {
		p.text = strings.TrimRight("## "+title+"\n\n"+p.text, "\n")
	}
	p.files, err = preReadDocFiles(a)
	return p, err
}

func panelContents(text string, files int) int {
	if text != "" {
		return files + 1
	}
	return files
}

// depositedPanels is what the server answered to a deposit.
type depositedPanels struct {
	labels []string // "1700.4", "1700.5 (b.png)", in order
	lastID string   // the last block written, section excepted
	round  int64
	raw    json.RawMessage
	// warnings the last answer that carried them gave; nil when none did
	warnings []apiv3.DeckWarning
}

// depositPanels writes the section, then the panel of the call: its text and
// title, then its files. The first of these blocks opens the panel and carries its
// choices and its place; the others join it. With --each, each file is a panel.
func (g *Operations) depositPanels(thread, docID string, p panelDeposit) (depositedPanels, error) {
	var d depositedPanels
	base := "/api/v3/threads/" + thread + "/decks/" + docID
	note := func(round int) {
		if round > 0 {
			d.round = int64(round)
		}
	}
	remember := func(b *apiv3.BlockResponse, content string) string {
		pos := blockNumber(b, 0)
		d.lastID = strconv.FormatInt(b.ID, 10)
		if g.blockCache != nil {
			g.blockCache.RememberBlock(g.sid, d.lastID, int64(b.Version), content)
		}
		return docID + "." + pos
	}
	if p.section != "" {
		var br apiv3.BlockCreatedResponse
		raw, err := g.sendTyped("POST", base+"/blocks", blockAddRequest{Type: "section", Content: "## " + p.section}, &br)
		if err != nil {
			return d, err
		}
		d.raw = raw
		note(br.Round)
		d.setWarnings(br.Warnings)
		d.labels = append(d.labels, "section \""+OneLine(p.section, 60)+"\"")
	}
	opening := p.into // the block that opens the panel, once there
	if p.text != "" {
		body := blockAddRequest{
			Type:        "text",
			Content:     p.text,
			Choices:     p.choices,
			Recommended: p.recommend,
			Beside:      p.beside,
		}
		var br apiv3.BlockCreatedResponse
		raw, err := g.sendTyped("POST", base+"/blocks", body, &br)
		if err != nil {
			return d, err
		}
		d.raw = raw
		note(br.Round)
		d.setWarnings(br.Warnings)
		blk := br.Block
		if blk.ID == 0 {
			_ = decodeContentValue(raw, &blk)
			if blk.ID == 0 {
				blk.ID = br.ID
				blk.Version = br.Version
				blk.Position = br.Position
				blk.Round = br.Round
			}
		}
		d.labels = append(d.labels, remember(&blk, p.text))
		opening = d.lastID
	}
	choices := ""
	if p.choices != nil {
		choices = marshalChoicesWire(p.choices)
	}
	var withChoices []apiv3.BlockResponse // the file blocks that open a panel with choices
	for i, f := range p.files {
		params := []Param{{"name", f.name}}
		if f.caption != "" {
			params = append(params, Param{"caption", f.caption})
		}
		fileChoices := choices
		// --each: the first file opens the row
		beside := p.beside && (i > 0 || !p.each || len(p.files) == 1)
		if opening != "" {
			fileChoices, beside = "", false
		}
		if fileChoices != "" {
			params = append(params, Param{"choices", fileChoices})
		}
		if beside {
			params = append(params, Param{"beside", "true"})
		}
		if opening != "" {
			params = append(params, Param{"panel", opening})
		}
		raw, err := g.depositFile(base+"/files"+Q(params...), f.data)
		if err != nil {
			return d, err
		}
		d.raw = raw
		var o apiv3.DeckFileResponse
		if err := decodeContentValue(raw, &o); err != nil {
			continue
		}
		note(o.Round)
		d.setWarnings(o.Warnings)
		if o.Block.ID > 0 {
			d.labels = append(d.labels, remember(&o.Block, "")+" ("+f.name+")")
			if fileChoices != "" {
				withChoices = append(withChoices, o.Block)
			}
			if !p.each && opening == "" {
				opening = d.lastID
			}
		} else {
			d.labels = append(d.labels, f.name)
		}
	}
	// a file cannot carry its recommended choice with it: it is set on the block after
	for _, b := range withChoices {
		if p.recommend == nil {
			break
		}
		if err := g.recommendBlock(thread, b, *p.recommend, &d); err != nil {
			return d, err
		}
	}
	return d, nil
}

// seenWith appends to the line of a write what the human will see of the deck,
// and the warnings the write's answer carried, each with the command that fixes
// it. The write is already done: a failed reading only says where to look.
func (g *Operations) seenWith(line, thread, docID string, full bool, warnings []apiv3.DeckWarning) string {
	var d apiv3.DeckDetailResponse
	_, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+docID, &d)
	if err != nil || d.Blocks == nil {
		out := line + "\nWhat the human will see: odea doc " + thread + " " + docID
		return appendWarnings(out, warningLines(thread, docID, warnings))
	}
	limit := panelSummaryMax
	if full {
		limit = 0
	}
	out := line + "\n" + attached(panelSummary(&d.DeckResponse, thread, limit))
	inDocsOnly := d.Audience != apiv3.DocumentAudienceAgents && !deckHasChoices(&d.DeckResponse)
	return appendWarnings(out, g.shownDocLines(thread, docID, warnings, d.HumanSeesChangeNow, inDocsOnly))
}

func deckHasChoices(d *apiv3.DeckResponse) bool {
	for _, b := range deckBlocks(d) {
		if !b.Archived && len(b.Choices) > 0 {
			return true
		}
	}
	return false
}

// panelSummary: what the human will see of a deck, panel by panel: what each
// one holds (a "+" line for each content beyond the first), its choices and its place,
// and how many decisions the deck asks. Beyond `limit` lines (0: no limit), the last ones.
func panelSummary(d *apiv3.DeckResponse, thread string, limit int) []string {
	docID := strconv.FormatInt(d.ID, 10)
	var lines []string
	decisions := 0
	previous := "" // the panel before, "" at the top of a deck or a chapter
	blocks := deckBlocks(d)
	for i := range blocks {
		b := &blocks[i]
		if b.Archived {
			continue
		}
		if b.Type == apiv3.BlockTypeSection {
			lines = append(lines, "  "+OneLine(derefStr(b.Heading), 80))
			previous = ""
			continue
		}
		if b.HeadingOnly {
			lines = append(lines, "  "+OneLine(firstLine(derefStr(b.Content)), 80))
			previous = ""
			continue
		}
		label := docID + "." + blockNumber(b, i)
		if b.Panel != nil {
			lines = append(lines, "    + "+label+"  "+panelContent(b))
			continue
		}
		line := "  " + label + "  " + panelContent(b)
		if len(b.Choices) == 0 {
			line += " · no choices"
		} else {
			decisions++
			line += " · choices: " + choiceListFor(b)
			if st := derefStr(b.Status); st != "" && st != "to_review" {
				line += " · decided: " + decidedLabel(b, st)
			}
		}
		if previous != "" && b.Beside != nil && *b.Beside {
			line += " · beside " + previous
		}
		previous = label
		lines = append(lines, line)
	}
	head := panelSummaryHeader(d, decisions)
	if len(lines) == 0 {
		lines = []string{"  (no panel yet)"}
	}
	if limit > 0 && len(lines) > limit {
		cut := len(lines) - limit
		lines = append([]string{"  … " + strconv.Itoa(cut) + " more above (odea doc " + thread + " " + docID + ")"}, lines[cut:]...)
	}
	lines = append([]string{head}, lines...)
	if q := questionLine(d); q != "" {
		lines = append([]string{q}, lines...)
	}
	return lines
}

func panelSummaryHeader(d *apiv3.DeckResponse, decisions int) string {
	head := "What the human will see"
	isAgents := d.Audience == apiv3.DocumentAudienceAgents
	if isAgents {
		head = "For agents, not for the human"
	}
	head += " · \"" + OneLine(d.Title, 80) + "\" · "
	isDraft := docStateLabel(d) == "draft"
	if isDraft {
		head += "draft, not delivered"
	} else {
		head += "delivered"
		if !isAgents && decisions > 0 {
			head += " · in \"For you\""
		}
	}
	switch decisions {
	case 0:
		if !isAgents && !isDraft {
			return head + " · in Documents and thread only (not in \"For you\", no --choices)"
		}
		return head + " · no decision asked"
	case 1:
		return head + " · 1 decision"
	default:
		return head + " · " + strconv.Itoa(decisions) + " decisions"
	}
}

// firstLine: the first line of a text that says something, without the hashes
// of a title.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimLeft(line, "# ")
}

// panelContent: `text "first words…"`, `image a.png "caption"`, `file a.pdf`.
func panelContent(b *apiv3.BlockResponse) string {
	if b.Type != apiv3.BlockTypeAttachment {
		return "text \"" + OneLine(firstLine(derefStr(b.Content)), 60) + "\""
	}
	var name, attType string
	if b.Attachment != nil {
		name = b.Attachment.Name
		attType = b.Attachment.Type
	}
	if name == "" {
		name = "?"
	}
	kind := "file"
	if strings.HasPrefix(attType, "image/") {
		kind = "image"
	}
	out := kind + " " + filepath.Base(name)
	if c := OneLine(derefStr(b.Caption), 60); c != "" {
		out += " \"" + c + "\""
	}
	return out
}

// choiceList: "Keep | Redo*", as --choices takes them.
func choiceList(choices []apiv3.DeckChoice) string {
	var l []string
	for _, c := range choices {
		label := c.Label
		if c.Resume {
			label += "*"
		}
		l = append(l, label)
	}
	return strings.Join(l, " | ")
}

func decidedLabel(b *apiv3.BlockResponse, status string) string {
	for _, c := range b.Choices {
		if c.Key == status {
			return c.Label
		}
	}
	return status
}

// choicesMark: " · choices: Keep | Redo*" on the line of a block, nothing
// without choices.
func choicesMark(b *apiv3.BlockResponse) string {
	if len(b.Choices) > 0 {
		return " · choices: " + choiceList(b.Choices)
	}
	return ""
}

// favoriteMark: the human's favorite of its section, nothing otherwise.
func favoriteMark(b *apiv3.BlockResponse) string {
	if b.Favorite {
		return " · favorite"
	}
	return ""
}

// placeMark: where a block stands: in the panel above it, or beside it.
func placeMark(b *apiv3.BlockResponse) string {
	if b.Panel != nil {
		return " · in the panel above"
	}
	if b.Beside != nil && *b.Beside {
		return " · beside"
	}
	return ""
}

// choiceLabels: the key of each choice of a block to its label, in lowercase
// like the earlier statuses ("kept").
func choiceLabels(b *apiv3.BlockResponse) map[string]string {
	m := map[string]string{}
	for _, c := range b.Choices {
		m[c.Key] = strings.ToLower(c.Label)
	}
	return m
}
