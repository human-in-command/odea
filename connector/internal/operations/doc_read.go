package operations

import (
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/local"
)

// -- doc list --

func docMultiThreadMark(d *deckPayload) string {
	if d == nil {
		return ""
	}
	if d.IsOrigin.set && !d.IsOrigin.val {
		var parts []string
		if oid, ok := d.OriginThreadID.Int64(); ok && oid > 0 {
			parts = append(parts, fmt.Sprintf("from thread #%d", oid))
		}
		mode := d.EffectiveAccessMode.String()
		if mode == "" {
			mode = d.AccessMode.String()
		}
		if mode == "read" {
			parts = append(parts, "read-only")
		}
		if len(parts) > 0 {
			return " · " + strings.Join(parts, " · ")
		}
		return ""
	}
	if n, ok := d.AttachedCount.Int64(); ok && n > 0 {
		word := "thread"
		if n > 1 {
			word = "threads"
		}
		return fmt.Sprintf(" · +%d %s", n, word)
	}
	return ""
}

func (g *Operations) docList(thread string) (Output, error) {
	var r deckListResp
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}), &r)
	if err != nil {
		return Output{}, err
	}
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		pyD := toPyJSONObject(d)
		line := "#" + d.ID.String() + " \"" + OneLine(d.Title.String(), 100) + "\"" + archiveMarkText(d.ArchivedAt.String()) + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) +
			" · " + docStateLabel(d) + " · " + docNatureLabel(d) + " · " + docRoundLabel(d) +
			" · " + nBlocks(d.BlockCount) + " · " + formatWho(d.Owner) + audienceMark(pyD) + docMultiThreadMark(d)
		if d.ArchivedAt.String() == "" && d.PinnedAt.String() != "" {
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

func blockNumber(b *blockPayload, index int) string {
	if b != nil {
		if p, ok := b.Position.Int64(); ok && p > 0 {
			return strconv.FormatInt(p, 10)
		}
	}
	return strconv.Itoa(index + 1)
}

func (g *Operations) cacheDeckBlocks(thread, deckID string, d *deckPayload) {
	if g.blockCache == nil || d == nil {
		return
	}
	var activeBlockID string
	activeCount := 0
	for i := range d.Blocks {
		b := &d.Blocks[i]
		bid := b.ID.String()
		ver, _ := b.Version.Int64()
		pos := blockNumber(b, i)
		content := b.Content.String()
		g.blockCache.RememberBlock(g.sid, thread, deckID, pos, bid, ver, content)
		if !b.Archived && b.Type.String() != "section" {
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
	var d deckPayload
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID, &d)
	if err != nil {
		return Output{}, err
	}
	g.cacheDeckBlocks(thread, deckID, &d)

	if blockRef != "" {
		b, pos := matchDeckBlock(d.Blocks, blockRef)
		if b == nil {
			return Output{}, &local.LocalRefusal{
				Code:     "not_found",
				Why:      "block " + deckID + "." + blockRef + " not found in document #" + deckID,
				WhatToDo: "read the whole document: odea doc " + thread + " " + deckID,
			}
		}
		lines := formatDocBlock(deckID, pos, b)
		return Output{Text: attached(lines), Raw: raw}, nil
	}

	pyD := toPyJSONObject(&d)
	lines := []string{
		"# " + d.Title.String() + " (doc #" + d.ID.String() + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) +
			" · " + docStateLabel(&d) + " · " + docNatureLabel(&d) + " · " + docRoundLabel(&d) +
			" · " + nBlocks(d.BlockCount) + " · " + formatWho(d.Owner) + audienceMark(pyD) + ")",
	}
	lines = append(lines, docOriginLines(&d)...)
	if d.ArchivedAt.String() != "" {
		by := ""
		if p := d.ArchivedBy.String(); p != "" {
			by = " by " + p
		}
		lines = append(lines, "archived"+by+" · "+HM(d.ArchivedAt.String())+
			" — read-only; to restore: odea doc restore "+thread+" "+d.ID.String())
	}
	if globals := remarkLines(d.GlobalRemarks); len(globals) > 0 {
		lines = append(append(lines, "", "document remarks:"), globals...)
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		pos := blockNumber(b, i)
		lines = append(lines, "")
		lines = append(lines, formatDocBlock(deckID, pos, b)...)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// docOriginLines: where the document comes from (attached from another thread) or
// the threads it is shared in.
func docOriginLines(d *deckPayload) []string {
	if d.IsOrigin.set && !d.IsOrigin.val {
		oid, ok := d.OriginThreadID.Int64()
		if !ok || oid <= 0 {
			return nil
		}
		meta := "attached from thread #" + strconv.FormatInt(oid, 10)
		if subj := OneLine(d.OriginThreadSubject.String(), 80); subj != "" {
			meta = "attached from thread \"" + subj + "\" (#" + strconv.FormatInt(oid, 10) + ")"
		}
		mode := d.EffectiveAccessMode.String()
		if mode == "" {
			mode = d.AccessMode.String()
		}
		if mode == "read" {
			meta += " · read-only"
		}
		return []string{meta}
	}
	var shared []string
	for _, ao := range d.AttachedThreads {
		item := "#" + ao.ThreadID.String()
		if subj := OneLine(ao.ThreadSubject.String(), 60); subj != "" {
			item += " \"" + subj + "\""
		}
		if ao.AccessMode.String() == "read" {
			item += " [read-only]"
		}
		shared = append(shared, item)
	}
	if len(shared) == 0 {
		return nil
	}
	return []string{"shared in: " + strings.Join(shared, ", ")}
}

func formatDocBlock(deckID, pos string, b *blockPayload) []string {
	label := deckID + "." + pos
	if b.Type.String() == "section" {
		head := "══ " + label + " section · " + b.Heading.String() + " · v" +
			b.Version.String() + " · " + formatWho(b.Owner)
		if b.Archived {
			head += " · archived"
		}
		head += nRemarks(b)
		lines := []string{head}
		if desc := b.Description.String(); desc != "" {
			lines = append(lines, desc)
		}
		if b.Attachment.present() {
			lines = append(lines, readAttachment(b))
		}
		return append(lines, blockRemarks(b)...)
	}
	head := "── " + label + " · v" + b.Version.String() + blockStatus(b.Status.String(), choiceLabels(b)) + " · " +
		formatWho(b.Owner) + " · " + HM(b.ModifiedAt.String()) + choicesMark(b) + placeMark(b)
	if b.Archived {
		head += " · archived"
	}
	head += nRemarks(b)
	lines := []string{head, blockBody(b)}
	return append(lines, blockRemarks(b)...)
}

func matchDeckBlock(blocks []blockPayload, blockRef string) (*blockPayload, string) {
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
		if b.ID.String() == blockRef {
			return b, blockNumber(b, i)
		}
	}
	return nil, ""
}

func resolveSingleBlock(blocks []blockPayload, deckID string) (*blockPayload, string, error) {
	var found *blockPayload
	var foundPos string
	count := 0
	for i := range blocks {
		b := &blocks[i]
		if b.Archived || b.Type.String() == "section" {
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
