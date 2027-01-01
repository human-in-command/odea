package operations

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

type docReplyRequest struct {
	Body    string `json:"body"`
	ReplyTo *int64 `json:"reply_to,omitempty"`
}

type docReadyRequest struct {
	Withdraw     bool `json:"withdraw"`
	CheckWriting bool `json:"check_writing"`
	Confirm      bool `json:"confirm"`
}

type draftPanelsBody struct {
	Details struct {
		Panels []struct {
			Position     int    `json:"position"`
			Progress     string `json:"progress"`
			Writer       string `json:"writer"`
			WritingSince string `json:"writing_since"`
		} `json:"panels"`
	} `json:"details"`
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

	var d apiv3.DeckResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID, &d); err != nil {
		return Output{}, err
	}
	g.cacheDeckBlocks(&d)
	blocks := deckBlocks(&d)
	var b *apiv3.BlockResponse
	var pos string
	if blockRef == "" {
		b, pos, err = resolveSingleBlock(blocks, deckID)
		if err != nil {
			return Output{}, err
		}
	} else {
		b, pos = matchDeckBlock(blocks, blockRef)
		if b == nil {
			return Output{}, &local.LocalRefusal{
				Code:     "not_found",
				Why:      "block " + deckID + "." + blockRef + " not found in document #" + deckID,
				WhatToDo: "read the document first: odea doc " + thread + " " + deckID,
			}
		}
	}

	var latestOpenID *int64
	for _, rm := range b.Remarks {
		if derefStr(rm.ResolvedAt) == "" && rm.ID > 0 {
			v := rm.ID
			latestOpenID = &v
		}
	}
	body := docReplyRequest{Body: replyText, ReplyTo: latestOpenID}
	var resp apiv3.BlockRemarkCreatedResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/blocks/"+strconv.FormatInt(b.ID, 10)+"/remarks", body, &resp)
	if err != nil {
		return Output{}, err
	}
	var remID string
	if resp.Remark.ID > 0 {
		remID = strconv.FormatInt(resp.Remark.ID, 10)
	}
	line := "ok remark #" + remID + " on doc #" + deckID + "." + pos
	if latestOpenID != nil {
		line += fmt.Sprintf(" (reply to #%d)", *latestOpenID)
	}
	line += " · thread " + thread
	return Output{Text: line, Raw: raw}, nil
}

func (g *Operations) docReady(a A, rest []string) (Output, error) {
	if len(rest) != 2 || !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
		return Output{}, usage("doc ready requires <thread> <n>",
			"odea doc ready <thread> <n> [--withdraw] [--confirm]")
	}
	thread, docID := rest[0], rest[1]
	body := docReadyRequest{Withdraw: a.Bool("withdraw"), CheckWriting: true, Confirm: a.Bool("confirm")}
	var r apiv3.DeckReadyResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+docID+"/ready", body, &r)
	if err != nil {
		return Output{}, g.draftRefusal(err, thread, docID)
	}
	if a.Bool("withdraw") {
		return Output{Text: "ok doc #" + docID + " back to draft · thread " + thread, Raw: raw}, nil
	}
	roundStr := ""
	if r.Round > 0 {
		roundStr = fmt.Sprintf(" (round %d)", r.Round)
	}
	return Output{Text: g.seenWith("ok doc #"+docID+" ready"+roundStr+" · thread "+thread, thread, docID, true, r.Warnings), Raw: raw}, nil
}

func (g *Operations) draftRefusal(err error, thread, docID string) error {
	var refusal *api.Refusal
	if !errors.As(err, &refusal) || refusal.ErrorName != string(apiv3.CodeDraftInProgress) {
		return err
	}
	var body draftPanelsBody
	_ = json.Unmarshal(refusal.Raw, &body)
	parts := make([]string, 0, len(body.Details.Panels))
	for _, panel := range body.Details.Panels {
		pos := docID + "." + strconv.Itoa(panel.Position)
		if panel.Progress != string(apiv3.PanelWriting) {
			parts = append(parts, pos+" to write")
			continue
		}
		writer := panel.Writer
		if writer == "" {
			writer = "another session"
		}
		parts = append(parts, pos+" being written by "+writer+" since "+g.hm(panel.WritingSince))
	}
	return &local.LocalRefusal{
		Code:     "draft_in_progress",
		Why:      strings.Join(parts, "; ") + ": the human would receive an unfinished text",
		WhatToDo: "wait until every panel is written or released (odea doc release " + thread + " " + docID + ".<n>), or deliver anyway: odea doc ready " + thread + " " + docID + " --confirm",
	}
}
