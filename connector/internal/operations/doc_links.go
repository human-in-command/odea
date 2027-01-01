package operations

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

type docAttachRequest struct {
	TargetThreadID *int64 `json:"target_thread_id,omitempty"`
	Readonly       bool   `json:"readonly,omitempty"`
	Confirm        bool   `json:"confirm,omitempty"`
	Audience       string `json:"audience,omitempty"`
}

type docDetachRequest struct {
	TargetThreadID int64 `json:"target_thread_id"`
}

func parseDocIDList(items []grammar.ArgValue) ([]int64, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]int64, 0, len(items))
	for _, item := range items {
		if n, ok := item.Int64(); ok && n > 0 {
			out = append(out, n)
			continue
		}
		if n, err := strconv.ParseInt(strings.TrimSpace(item.String()), 10, 64); err == nil && n > 0 {
			out = append(out, n)
			continue
		}
		return nil, usage("invalid document number "+item.String(), "pass positive integer IDs with --doc <id>")
	}
	return out, nil
}

func (g *Operations) docAttach(a A, rest []string) (Output, error) {
	var pathThread, docID, targetThread string
	var body docAttachRequest
	switch len(rest) {
	case 2:
		if !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
			return Output{}, usage("doc attach requires <target-thread> <doc>",
				"odea doc attach <target-thread> <doc> [--readonly] [--confirm] [--for human]")
		}
		pathThread, docID, targetThread = rest[0], rest[1], rest[0]
	case 3:
		if !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) || !isPositiveInt(rest[2]) {
			return Output{}, usage("doc attach requires <source-thread> <doc> <target-thread>",
				"odea doc attach <target-thread> <doc> [--readonly] [--confirm] [--for human]")
		}
		pathThread, docID, targetThread = rest[0], rest[1], rest[2]
		tid, _ := strconv.ParseInt(targetThread, 10, 64)
		body.TargetThreadID = &tid
	default:
		return Output{}, usage("doc attach requires <target-thread> <doc>",
			"odea doc attach <target-thread> <doc> [--readonly] [--confirm] [--for human]")
	}
	if a.Bool("readonly") {
		body.Readonly = true
	}
	if a.Bool("confirm") {
		body.Confirm = true
	}
	if audience := strings.TrimSpace(a.String("for")); audience != "" {
		if audience != "human" {
			return Output{}, usage("doc attach only supports --for human (got --for "+audience+")",
				"odea doc attach <target-thread> <doc> [--readonly] [--confirm | --for human]")
		}
		body.Audience = "human"
	}
	var r apiv3.DeckAttachResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+pathThread+"/decks/"+docID+"/attach", body, &r)
	if err != nil {
		return Output{}, err
	}
	resolvedID := ""
	if r.DocumentID > 0 {
		resolvedID = strconv.FormatInt(r.DocumentID, 10)
	} else if r.DeckID > 0 {
		resolvedID = strconv.FormatInt(r.DeckID, 10)
	}
	if resolvedID == "" {
		resolvedID = docID
	}
	title := OneLine(r.Title, 100)
	if r.Already {
		return Output{Text: "ok doc #" + resolvedID + " already attached to thread " + targetThread, Raw: raw}, nil
	}
	line := "ok doc #" + resolvedID
	if title != "" {
		line += " \"" + title + "\""
	}
	line += " attached to thread " + targetThread
	if r.OriginThreadID > 0 {
		line += fmt.Sprintf(" (origin: thread #%d)", r.OriginThreadID)
	}
	mode := r.EffectiveAccessMode
	if mode == "" {
		mode = r.AccessMode
	}
	if mode == apiv3.DeckAccessModeRead {
		line += " [read-only]"
	}
	return Output{Text: line, Raw: raw}, nil
}

func (g *Operations) docDetach(_ A, rest []string) (Output, error) {
	var pathThread, docID, targetThread string
	var body *docDetachRequest
	switch len(rest) {
	case 2:
		if !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
			return Output{}, usage("doc detach requires <thread> <doc>",
				"odea doc detach <thread> <doc>")
		}
		pathThread, docID, targetThread = rest[0], rest[1], rest[0]
	case 3:
		if !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) || !isPositiveInt(rest[2]) {
			return Output{}, usage("doc detach requires <origin-thread> <doc> <target-thread>",
				"odea doc detach <thread> <doc>")
		}
		pathThread, docID, targetThread = rest[0], rest[1], rest[2]
		tid, _ := strconv.ParseInt(targetThread, 10, 64)
		body = &docDetachRequest{TargetThreadID: tid}
	default:
		return Output{}, usage("doc detach requires <thread> <doc>",
			"odea doc detach <thread> <doc>")
	}
	var r apiv3.DeckDetachResponse
	var raw json.RawMessage
	var err error
	path := "/api/v3/threads/" + pathThread + "/decks/" + docID + "/detach"
	if body == nil {
		raw, err = g.sendTyped("POST", path, nil, &r)
	} else {
		raw, err = g.sendTyped("POST", path, body, &r)
	}
	if err != nil {
		return Output{}, err
	}
	resolvedID := ""
	if r.DocumentID > 0 {
		resolvedID = strconv.FormatInt(r.DocumentID, 10)
	} else if r.DeckID > 0 {
		resolvedID = strconv.FormatInt(r.DeckID, 10)
	}
	if resolvedID == "" {
		resolvedID = docID
	}
	title := OneLine(r.Title, 100)
	line := "ok doc #" + resolvedID
	if title != "" {
		line += " \"" + title + "\""
	}
	line += " detached from thread " + targetThread
	return Output{Text: line, Raw: raw}, nil
}

func (g *Operations) docStateAction(act string, rest []string) (Output, error) {
	if len(rest) != 2 || !isPositiveInt(rest[0]) {
		return Output{}, usage("doc "+act+" requires <thread> <n>[.<block>]",
			"odea doc "+act+" <thread> <n>")
	}
	thread := rest[0]
	deckID, blockRef, err := parseDocTarget(rest[1])
	if err != nil {
		return Output{}, err
	}
	if blockRef != "" {
		if act != "archive" && act != "restore" {
			return Output{}, usage(act+" applies to a whole document, not a single block",
				"odea doc "+act+" "+thread+" "+deckID)
		}
		blockID, pos, ver, _, _, err := g.resolveBlockForEdit(thread, deckID, blockRef)
		if err != nil {
			return Output{}, err
		}
		var r apiv3.BlockEditedResponse
		raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/blocks/"+blockID+"/"+act, versionRequest{Version: ver}, &r)
		if err != nil {
			return Output{}, err
		}
		if r.Version > 0 && g.blockCache != nil {
			g.blockCache.RememberBlock(g.sid, blockID, int64(r.Version), derefStr(r.Content))
			g.blockCache.RememberRead(g.sid, map[string]BlockVersionEntry{blockID: {
				Version:  int64(r.Version),
				Content:  derefStr(r.Content),
				Archived: act == "archive",
			}})
		}
		done := "archived"
		if act == "restore" {
			done = "restored"
		}
		out := "ok doc #" + deckID + "." + pos + " " + done + " (v" + strconv.Itoa(r.Version) + ") · thread " + thread
		return Output{Text: appendWarnings(out, g.shownLines(thread, deckID, r.Warnings, r.HumanSeesChangeNow)), Raw: raw}, nil
	}

	var r apiv3.DeckResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+deckID+"/"+act, nil, &r)
	if err != nil {
		return Output{}, err
	}
	done := map[string]string{
		"archive": "archived",
		"restore": "restored",
		"pin":     "pinned",
		"unpin":   "unpinned",
		"confirm": "confirmed still valid",
	}[act]
	title := OneLine(r.Title, 100)
	if title != "" {
		return Output{Text: "ok doc #" + deckID + " \"" + title + "\" " + done + " · thread " + thread, Raw: raw}, nil
	}
	return Output{Text: "ok doc #" + deckID + " " + done + " · thread " + thread, Raw: raw}, nil
}
