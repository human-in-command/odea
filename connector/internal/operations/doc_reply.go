package operations

import (
	"fmt"
	"strings"

	"odea/connector/internal/local"
)

// -- doc reply --

type docReplyRequest struct {
	Body    string `json:"body"`
	ReplyTo *int64 `json:"reply_to,omitempty"`
}

type docReadyRequest struct {
	Withdraw bool `json:"withdraw"`
}

func (g *Operations) docReply(a A, rest []string, text *string) (Output, error) {
	if len(rest) < 2 || !isPositiveInt(rest[0]) {
		return Output{}, usage("doc reply requires <thread> <n>[.<block>] [\"text\"]",
			"odea doc reply <thread> <n>.<block> \"Done\"")
	}
	thread := rest[0]
	deckID, blockRef, err := parseDocTarget(rest[1])
	if err != nil {
		return Output{}, err
	}
	replyText := strings.TrimSpace(strings.Join(rest[2:], " "))
	if replyText == "" && text != nil {
		replyText = strings.TrimSpace(*text)
	}
	if replyText == "" {
		return Output{}, usage("doc reply requires text (argument or standard input)",
			"odea doc reply "+thread+" "+rest[1]+" \"Done\"")
	}

	var d deckPayload
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID, &d); err != nil {
		return Output{}, err
	}
	g.cacheDeckBlocks(thread, deckID, &d)
	var b *blockPayload
	var pos string
	if blockRef == "" {
		b, pos, err = resolveSingleBlock(d.Blocks, deckID)
		if err != nil {
			return Output{}, err
		}
	} else {
		b, pos = matchDeckBlock(d.Blocks, blockRef)
		if b == nil {
			return Output{}, &local.LocalRefusal{
				Code:     "not_found",
				Why:      "block " + deckID + "." + blockRef + " not found in document #" + deckID,
				WhatToDo: "read the document first: odea doc " + thread + " " + deckID,
			}
		}
	}

	// Find latest open remark on this block, if any.
	var latestOpenID *int64
	for _, rm := range b.Remarks {
		if !hasRawValue(rm.ResolvedAt) {
			if id, ok := rm.ID.Int64(); ok {
				v := id
				latestOpenID = &v
			}
		}
	}
	body := docReplyRequest{Body: replyText, ReplyTo: latestOpenID}
	var resp blockRemarkResp
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/blocks/"+b.ID.String()+"/remarks", body, &resp)
	if err != nil {
		return Output{}, err
	}
	var remID string
	if resp.Remark.present() {
		remID = resp.Remark.ID.String()
	}
	line := "ok remark #" + remID + " on doc #" + deckID + "." + pos
	if latestOpenID != nil {
		line += fmt.Sprintf(" (reply to #%d)", *latestOpenID)
	}
	line += " · thread " + thread
	return Output{Text: line, Raw: raw}, nil
}

// -- doc ready --

func (g *Operations) docReady(a A, rest []string) (Output, error) {
	if len(rest) != 2 || !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
		return Output{}, usage("doc ready requires <thread> <n>",
			"odea doc ready <thread> <n> [--withdraw]")
	}
	thread, docID := rest[0], rest[1]
	body := docReadyRequest{Withdraw: a.Bool("withdraw")}
	var r docReadyResp
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+docID+"/ready", body, &r)
	if err != nil {
		return Output{}, err
	}
	if a.Bool("withdraw") {
		return Output{Text: "ok doc #" + docID + " back to draft · thread " + thread, Raw: raw}, nil
	}
	roundStr := ""
	if rv, ok := r.Round.Int64(); ok && rv > 0 {
		roundStr = fmt.Sprintf(" (round %d)", rv)
	}
	return Output{Text: g.seenByHuman("ok doc #"+docID+" ready"+roundStr+" · thread "+thread, thread, docID, true), Raw: raw}, nil
}
