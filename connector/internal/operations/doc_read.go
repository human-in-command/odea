package operations

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

func docMultiThreadMark(d *apiv3.DeckResponse, isOriginSet bool) string {
	if d == nil {
		return ""
	}
	if isOriginSet && !d.IsOrigin {
		var parts []string
		if d.OriginThreadID > 0 {
			parts = append(parts, fmt.Sprintf("from thread #%d", d.OriginThreadID))
		}
		mode := d.EffectiveAccessMode
		if mode == "" {
			mode = d.AccessMode
		}
		if mode == apiv3.DeckAccessModeRead {
			parts = append(parts, "read-only")
		}
		if len(parts) > 0 {
			return " · " + strings.Join(parts, " · ")
		}
		return ""
	}
	if d.AttachedCount > 0 {
		word := "thread"
		if d.AttachedCount > 1 {
			word = "threads"
		}
		return fmt.Sprintf(" · +%d %s", d.AttachedCount, word)
	}
	return ""
}

func deckBlocks(d *apiv3.DeckResponse) []apiv3.BlockResponse {
	if d == nil || d.Blocks == nil {
		return nil
	}
	return *d.Blocks
}

func (g *Operations) docList(thread string) (Output, error) {
	var r apiv3.DeckListResponse
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", "200"}), &r)
	if err != nil {
		return Output{}, err
	}
	rawItems := rawArrayObjects(raw, "items")
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		isOriginSet := i < len(rawItems) && rawHasNonNullField(rawItems[i], "is_origin")
		archivedAt := derefStr(d.ArchivedAt)
		pinnedAt := derefStr(d.PinnedAt)
		line := "#" + strconv.FormatInt(d.ID, 10) + " \"" + OneLine(d.Title, 100) + "\"" + archiveMarkText(archivedAt) + pinMarkText(archivedAt, pinnedAt) +
			" · " + docStateLabel(&d.DeckResponse) + " · " + docNatureLabel(&d.DeckResponse) + " · " + docRoundLabel(&d.DeckResponse) +
			" · " + nBlocks(d.BlockCount) + " · " + formatWho(d.Owner) + audienceMark(audienceFromDeckListItem(d)) + docMultiThreadMark(&d.DeckResponse, isOriginSet)
		if archivedAt == "" && pinnedAt != "" {
			pins = append(pins, line)
		} else {
			others = append(others, line)
		}
	}
	lines := append(pins, others...)
	if len(lines) == 0 {
		return Output{Text: "no documents", Raw: raw}, nil
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func blockNumber(b *apiv3.BlockResponse, index int) string {
	if b != nil && b.Position > 0 {
		return strconv.Itoa(b.Position)
	}
	return strconv.Itoa(index + 1)
}

func (g *Operations) cacheDeckBlocks(d *apiv3.DeckResponse) {
	if g.blockCache == nil || d == nil {
		return
	}
	blocks := deckBlocks(d)
	for i := range blocks {
		b := &blocks[i]
		bid := strconv.FormatInt(b.ID, 10)
		g.blockCache.RememberBlock(g.sid, bid, int64(b.Version), derefStr(b.Content))
	}
}

func (g *Operations) docRead(thread, rawTarget string) (Output, error) {
	deckID, blockRef, err := parseDocTarget(rawTarget)
	if err != nil {
		return Output{}, err
	}
	var d apiv3.DeckDetailResponse
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID, &d)
	if err != nil {
		return Output{}, err
	}
	g.cacheDeckBlocks(&d.DeckResponse)
	blocks := deckBlocks(&d.DeckResponse)

	if blockRef != "" {
		b, pos := matchDeckBlock(blocks, blockRef)
		if b == nil {
			return Output{}, &local.LocalRefusal{
				Code:     "not_found",
				Why:      "block " + deckID + "." + blockRef + " not found in document #" + deckID,
				WhatToDo: "read the whole document: odea doc " + thread + " " + deckID,
			}
		}
		g.rememberRead([]apiv3.BlockResponse{*b})
		lines := formatDocBlock(deckID, pos, b, g.tzLocation(), g.nowTime())
		return Output{Text: attached(lines), Raw: raw}, nil
	}
	return g.docWhole(thread, deckID, &d, raw), nil
}

func (g *Operations) docWhole(thread, deckID string, deck *apiv3.DeckDetailResponse, raw json.RawMessage) Output {
	blocks := deckBlocks(&deck.DeckResponse)
	pinnedAt := derefStr(deck.PinnedAt)
	archivedAt := derefStr(deck.ArchivedAt)
	deckIDStr := strconv.FormatInt(deck.ID, 10)
	lines := []string{
		"# " + deck.Title + " (doc #" + deckIDStr + pinMarkText(archivedAt, pinnedAt) +
			" · " + docStateLabel(&deck.DeckResponse) + " · " + docNatureLabel(&deck.DeckResponse) + " · " + docRoundLabel(&deck.DeckResponse) +
			" · " + nBlocks(deck.BlockCount) + " · " + formatWho(deck.Owner) + audienceMark(audienceFromDeck(&deck.DeckResponse, raw)) + ")",
	}
	lines = append(lines, docOriginLines(&deck.DeckResponse, rawHasNonNullField(raw, "is_origin"))...)
	if summary := panelProgressSummary(blocks); summary != "" {
		lines = append(lines, summary)
	}
	now := g.nowTime()
	if archivedAt != "" {
		by := ""
		if p := derefStr(deck.ArchivedBy); p != "" {
			by = " by " + p
		}
		lines = append(lines, "archived"+by+" · "+g.hm(archivedAt)+
			" — read-only; to restore: odea doc restore "+thread+" "+deckIDStr)
	}
	loc := g.tzLocation()
	if globals := remarkLines(deck.GlobalRemarks, loc); len(globals) > 0 {
		lines = append(append(lines, "", "document remarks:"), globals...)
	}
	for i := range blocks {
		b := &blocks[i]
		pos := blockNumber(b, i)
		lines = append(lines, "")
		lines = append(lines, formatDocBlock(deckID, pos, b, loc, now)...)
	}
	g.rememberRead(blocks)
	return Output{Text: attached(lines), Raw: raw}
}

const docChangedMaxLines = 40

func (g *Operations) docReadChanged(thread, rawTarget string) (Output, error) {
	deckID, blockRef, err := parseDocTarget(rawTarget)
	if err != nil {
		return Output{}, err
	}
	if blockRef != "" {
		return Output{}, usage("--changed reads a whole document, not one panel",
			"odea doc "+thread+" "+deckID+" --changed")
	}
	var deck apiv3.DeckDetailResponse
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID+"?archived=true", &deck)
	if err != nil {
		return Output{}, err
	}
	all := deckBlocks(&deck.DeckResponse)
	visible := visibleBlocks(all)
	view := deck.DeckResponse
	view.Blocks = &visible
	g.cacheDeckBlocks(&view)
	if !g.hasReadAnyBlock(all) {
		deck.Blocks = &visible
		whole := g.docWhole(thread, deckID, &deck, raw)
		return Output{Text: "never read by this session: the whole document\n" + whole.Text, Raw: raw}, nil
	}
	loc := g.tzLocation()
	var lines []string
	unchanged := 0
	for i := range all {
		block := &all[i]
		previous, known := g.blockCache.LookupRead(g.sid, strconv.FormatInt(block.ID, 10))
		if block.Archived && (!known || previous.Archived) {
			continue
		}
		if !block.Archived && known && !previous.Archived && previous.Version == int64(block.Version) {
			unchanged++
			continue
		}
		lines = append(lines, panelChangeLines(thread, deckID, blockNumber(block, i), block, previous, known, loc)...)
	}
	g.rememberRead(all)
	if len(lines) == 0 {
		lines = append(lines, "no change since your last read")
	}
	return Output{Text: attached(append(lines, unchangedLine(unchanged))), Raw: raw}, nil
}

func visibleBlocks(blocks []apiv3.BlockResponse) []apiv3.BlockResponse {
	var visible []apiv3.BlockResponse
	for i := range blocks {
		if !blocks[i].Archived {
			visible = append(visible, blocks[i])
		}
	}
	return visible
}

func (g *Operations) hasReadAnyBlock(blocks []apiv3.BlockResponse) bool {
	for i := range blocks {
		if _, ok := g.blockCache.LookupRead(g.sid, strconv.FormatInt(blocks[i].ID, 10)); ok {
			return true
		}
	}
	return false
}

func (g *Operations) rememberRead(blocks []apiv3.BlockResponse) {
	if g.blockCache == nil {
		return
	}
	entries := make(map[string]BlockVersionEntry, len(blocks))
	for i := range blocks {
		block := &blocks[i]
		entries[strconv.FormatInt(block.ID, 10)] = BlockVersionEntry{
			Version:  int64(block.Version),
			Content:  panelText(block),
			Archived: block.Archived,
		}
	}
	g.blockCache.RememberRead(g.sid, entries)
}

func panelText(block *apiv3.BlockResponse) string {
	if block.Type == apiv3.BlockTypeSection {
		return derefStr(block.Heading) + "\n" + derefStr(block.Description)
	}
	return derefStr(block.Content)
}

func panelChangeLines(thread, deckID, pos string, block *apiv3.BlockResponse, previous BlockVersionEntry, known bool, loc *time.Location) []string {
	label := deckID + "." + pos
	current := int64(block.Version)
	state, version := "changed", "v"+strconv.FormatInt(current, 10)
	switch {
	case !known:
		state = "new"
	case previous.Version != current:
		version = "v" + strconv.FormatInt(previous.Version, 10) + " → v" + strconv.FormatInt(current, 10)
	default:
		state = "archived"
	}
	markers := []string{state}
	if block.Archived && state != "archived" {
		markers = append(markers, "archived")
	}
	who := block.ModifiedBy
	if !actorPresent(who) {
		who = block.Owner
	}
	head := "── " + label + " · " + version + " · " + strings.Join(markers, " · ") + " · " +
		formatWho(who) + " · " + HM(block.ModifiedAt, loc)
	lines := []string{head}
	removed, added := changedTextLines(previous.Content, panelText(block))
	if len(removed)+len(added) == 0 {
		if state == "changed" {
			lines = append(lines, "  no change in the text: the choices, the caption or the file changed")
		}
		return lines
	}
	var diff []string
	for _, line := range removed {
		diff = append(diff, "  - "+line)
	}
	for _, line := range added {
		diff = append(diff, "  + "+line)
	}
	if len(diff) > docChangedMaxLines {
		hidden := len(diff) - docChangedMaxLines
		diff = append(diff[:docChangedMaxLines], "  … "+strconv.Itoa(hidden)+" more changed lines: odea doc "+thread+" "+label)
	}
	return append(lines, diff...)
}

func changedTextLines(previous, current string) (removed, added []string) {
	before := splitPanelText(previous)
	after := splitPanelText(current)
	start := 0
	for start < len(before) && start < len(after) && before[start] == after[start] {
		start++
	}
	endBefore, endAfter := len(before), len(after)
	for endBefore > start && endAfter > start && before[endBefore-1] == after[endAfter-1] {
		endBefore--
		endAfter--
	}
	return before[start:endBefore], after[start:endAfter]
}

func splitPanelText(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func unchangedLine(count int) string {
	if count == 1 {
		return "1 unchanged panel"
	}
	return strconv.Itoa(count) + " unchanged panels"
}

func docOriginLines(d *apiv3.DeckResponse, isOriginSet bool) []string {
	if isOriginSet && !d.IsOrigin {
		if d.OriginThreadID <= 0 {
			return nil
		}
		oidStr := strconv.FormatInt(d.OriginThreadID, 10)
		meta := "attached from thread #" + oidStr
		if subj := OneLine(d.OriginThreadSubject, 80); subj != "" {
			meta = "attached from thread \"" + subj + "\" (#" + oidStr + ")"
		}
		mode := d.EffectiveAccessMode
		if mode == "" {
			mode = d.AccessMode
		}
		if mode == apiv3.DeckAccessModeRead {
			meta += " · read-only"
		}
		return []string{meta}
	}
	var shared []string
	for _, ao := range d.AttachedThreads {
		item := "#" + strconv.FormatInt(ao.ThreadID, 10)
		if subj := OneLine(ao.ThreadSubject, 60); subj != "" {
			item += " \"" + subj + "\""
		}
		if ao.AccessMode == apiv3.DeckAccessModeRead {
			item += " [read-only]"
		}
		shared = append(shared, item)
	}
	if len(shared) == 0 {
		return nil
	}
	return []string{"shared in: " + strings.Join(shared, ", ")}
}

func formatDocBlock(deckID, pos string, b *apiv3.BlockResponse, loc *time.Location, now time.Time) []string {
	label := deckID + "." + pos
	if b.Type == apiv3.BlockTypeSection {
		head := "══ " + label + " section · " + derefStr(b.Heading) + " · v" +
			strconv.Itoa(b.Version) + " · " + formatWho(b.Owner)
		if b.Archived {
			head += " · archived"
		}
		head += nRemarks(b)
		lines := []string{head}
		if desc := derefStr(b.Description); desc != "" {
			lines = append(lines, desc)
		}
		if b.Attachment != nil {
			lines = append(lines, readAttachment(b))
		}
		return append(lines, blockRemarks(b, loc)...)
	}
	head := "── " + label + " · v" + strconv.Itoa(b.Version) + panelProgressMark(b, now) + blockStatus(derefStr(b.Status), choiceLabels(b)) + " · " +
		formatWho(b.Owner) + " · " + HM(b.ModifiedAt, loc) + choicesMark(b) + placeMark(b) + favoriteMark(b)
	if b.Archived {
		head += " · archived"
	}
	head += nRemarks(b)
	lines := []string{head, blockBody(b)}
	return append(lines, blockRemarks(b, loc)...)
}

func panelProgressMark(block *apiv3.BlockResponse, now time.Time) string {
	if block.Progress == nil {
		return ""
	}
	switch *block.Progress {
	case apiv3.PanelToWrite:
		return " · to write"
	case apiv3.PanelWriting:
		who := "being written"
		if block.Writer != nil {
			who = "being written by " + formatWho(*block.Writer)
		}
		if block.WritingSince != nil {
			if since, err := time.Parse(time.RFC3339Nano, *block.WritingSince); err == nil {
				minutes := max(0, int(now.Sub(since).Minutes()))
				who += " for " + strconv.Itoa(minutes) + " min"
			}
		}
		return " · " + who
	}
	return ""
}

func panelProgressSummary(blocks []apiv3.BlockResponse) string {
	total, written, pending := 0, 0, false
	for i := range blocks {
		block := &blocks[i]
		if block.Archived || block.Progress == nil {
			continue
		}
		total++
		switch *block.Progress {
		case apiv3.PanelWritten:
			written++
		case apiv3.PanelToWrite, apiv3.PanelWriting:
			pending = true
		}
	}
	if !pending {
		return ""
	}
	return fmt.Sprintf("%d of %d panels written", written, total)
}

func matchDeckBlock(blocks []apiv3.BlockResponse, blockRef string) (*apiv3.BlockResponse, string) {
	for i := range blocks {
		b := &blocks[i]
		pos := blockNumber(b, i)
		if pos == blockRef {
			return b, pos
		}
	}
	for i := range blocks {
		b := &blocks[i]
		if strconv.FormatInt(b.ID, 10) == blockRef {
			return b, blockNumber(b, i)
		}
	}
	return nil, ""
}

func resolveSingleBlock(blocks []apiv3.BlockResponse, deckID string) (*apiv3.BlockResponse, string, error) {
	var found *apiv3.BlockResponse
	var foundPos string
	count := 0
	for i := range blocks {
		b := &blocks[i]
		if b.Archived || b.Type == apiv3.BlockTypeSection {
			continue
		}
		count++
		found = b
		foundPos = blockNumber(b, i)
	}
	if count == 0 {
		return nil, "", usage("document #"+deckID+" has no editable block", "add a block first with odea doc add")
	}
	if count > 1 {
		return nil, "", usage(fmt.Sprintf("document #%s has %d blocks: specify %s.<block>", deckID, count, deckID),
			"read the document first with odea doc <thread> "+deckID)
	}
	return found, foundPos, nil
}
