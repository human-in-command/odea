package operations

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

// -- doc list --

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
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}), &r)
	if err != nil {
		return Output{}, err
	}
	rawItems := rawArrayObjects(rawBytesOf(raw), "items")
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

// -- doc read --

func blockNumber(b *apiv3.BlockResponse, index int) string {
	if b != nil && b.Position > 0 {
		return strconv.Itoa(b.Position)
	}
	return strconv.Itoa(index + 1)
}

func (g *Operations) cacheDeckBlocks(thread, deckID string, d *apiv3.DeckResponse) {
	if g.blockCache == nil || d == nil {
		return
	}
	blocks := deckBlocks(d)
	var activeBlockID string
	activeCount := 0
	for i := range blocks {
		b := &blocks[i]
		bid := strconv.FormatInt(b.ID, 10)
		pos := blockNumber(b, i)
		g.blockCache.RememberBlock(g.sid, thread, deckID, pos, bid, int64(b.Version), derefStr(b.Content))
		if !b.Archived && b.Type != apiv3.BlockTypeSection {
			activeCount++
			activeBlockID = bid
		}
	}
	if activeCount == 1 && activeBlockID != "" {
		g.blockCache.RememberSingleBlock(g.sid, thread, deckID, activeBlockID)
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
	g.cacheDeckBlocks(thread, deckID, &d.DeckResponse)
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
		lines := formatDocBlock(deckID, pos, b, g.tzLocation())
		return Output{Text: attached(lines), Raw: raw}, nil
	}

	pinnedAt := derefStr(d.PinnedAt)
	archivedAt := derefStr(d.ArchivedAt)
	deckIDStr := strconv.FormatInt(d.ID, 10)
	lines := []string{
		"# " + d.Title + " (doc #" + deckIDStr + pinMarkText(archivedAt, pinnedAt) +
			" · " + docStateLabel(&d.DeckResponse) + " · " + docNatureLabel(&d.DeckResponse) + " · " + docRoundLabel(&d.DeckResponse) +
			" · " + nBlocks(d.BlockCount) + " · " + formatWho(d.Owner) + audienceMark(audienceFromDeck(&d.DeckResponse, rawBytesOf(raw))) + ")",
	}
	lines = append(lines, docOriginLines(&d.DeckResponse, rawHasNonNullField(rawBytesOf(raw), "is_origin"))...)
	if archivedAt != "" {
		by := ""
		if p := derefStr(d.ArchivedBy); p != "" {
			by = " by " + p
		}
		lines = append(lines, "archived"+by+" · "+g.hourMinute(archivedAt)+
			" — read-only; to restore: odea doc restore "+thread+" "+deckIDStr)
	}
	loc := g.tzLocation()
	if globals := remarkLines(d.GlobalRemarks, loc); len(globals) > 0 {
		lines = append(append(lines, "", "document remarks:"), globals...)
	}
	for i := range blocks {
		b := &blocks[i]
		pos := blockNumber(b, i)
		lines = append(lines, "")
		lines = append(lines, formatDocBlock(deckID, pos, b, loc)...)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// docOriginLines: where the document comes from (attached from another thread) or
// the threads it is shared in.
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

func formatDocBlock(deckID, pos string, b *apiv3.BlockResponse, loc *time.Location) []string {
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
	head := "── " + label + " · v" + strconv.Itoa(b.Version) + blockStatus(derefStr(b.Status), choiceLabels(b)) + " · " +
		formatWho(b.Owner) + " · " + HM(b.ModifiedAt, loc) + choicesMark(b) + placeMark(b)
	if b.Archived {
		head += " · archived"
	}
	head += nRemarks(b)
	lines := []string{head, blockBody(b)}
	return append(lines, blockRemarks(b, loc)...)
}

func matchDeckBlock(blocks []apiv3.BlockResponse, blockRef string) (*apiv3.BlockResponse, string) {
	// First match by position / 1-based index (matches <n>.<pos> printed by doc read).
	for i := range blocks {
		b := &blocks[i]
		pos := blockNumber(b, i)
		if pos == blockRef {
			return b, pos
		}
	}
	// Fallback: match by raw block ID.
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
