package operations

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

// -- doc edit --

type blockEditRequest struct {
	Version     int64        `json:"version"`
	Content     *string      `json:"content,omitempty"`
	Caption     *string      `json:"caption,omitempty"`
	Attachment  *int64       `json:"attachment,omitempty"`
	Choices     *[]docChoice `json:"choices,omitempty"`
	Recommended *int64       `json:"recommended,omitempty"`
	Beside      *bool        `json:"beside,omitempty"`
}

func (g *Operations) resolveBlockForEdit(thread, deckID, blockRef string) (blockID, pos string, ver int64, replaceNotice string, err error) {
	if g.blockCache != nil {
		if bid, entry, ok := g.blockCache.ResolveTarget(g.sid, thread, deckID, blockRef); ok && entry.Version > 0 {
			p := blockRef
			if p == "" {
				p = "1"
			}
			return bid, p, entry.Version, "", nil
		}
	}
	var d apiv3.DeckResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+deckID, &d); err != nil {
		return "", "", 0, "", err
	}
	g.cacheDeckBlocks(thread, deckID, &d)
	blocks := deckBlocks(&d)
	var b *apiv3.BlockResponse
	if blockRef == "" {
		b, pos, err = resolveSingleBlock(blocks, deckID)
		if err != nil {
			return "", "", 0, "", err
		}
	} else {
		b, pos = matchDeckBlock(blocks, blockRef)
		if b == nil {
			return "", "", 0, "", &local.LocalRefusal{
				Code:     "not_found",
				Why:      "block " + deckID + "." + blockRef + " not found in document #" + deckID,
				WhatToDo: "read the document first: odea doc " + thread + " " + deckID,
			}
		}
	}
	ver = int64(b.Version)
	who := b.ModifiedBy
	if !actorPresent(who) {
		who = b.Owner
	}
	by := formatWho(who)
	at := g.hourMinute(b.ModifiedAt)
	notice := fmt.Sprintf("replacing v%d (%s, %s)", ver, by, at)
	return strconv.FormatInt(b.ID, 10), pos, ver, notice, nil
}

func firstTwoDiffLines(current, proposed string) []string {
	curLines := strings.Split(strings.TrimRight(current, "\n"), "\n")
	newLines := strings.Split(strings.TrimRight(proposed, "\n"), "\n")
	maxLen := len(curLines)
	if len(newLines) > maxLen {
		maxLen = len(newLines)
	}
	var diff []string
	for i := 0; i < maxLen && len(diff) < 2; i++ {
		var a, b string
		if i < len(curLines) {
			a = curLines[i]
		}
		if i < len(newLines) {
			b = newLines[i]
		}
		if a == b {
			continue
		}
		if i < len(curLines) && len(diff) < 2 {
			diff = append(diff, "- "+a)
		}
		if i < len(newLines) && len(diff) < 2 {
			diff = append(diff, "+ "+b)
		}
	}
	return diff
}

func (g *Operations) docEdit(a A, rest []string, text *string) (Output, error) {
	req, err := parseDocEdit(a, rest, text)
	if err != nil {
		return Output{}, err
	}
	thread, deckID := req.thread, req.deckID
	if req.question != nil {
		return g.docEditQuestion(thread, deckID, *req.question)
	}

	var uploadedAttachmentID *int64
	if req.hasFile {
		if uploadedAttachmentID, err = g.uploadEditFile(thread, req.files[0]); err != nil {
			return Output{}, err
		}
	}

	blockID, pos, ver, replaceNotice, err := g.resolveBlockForEdit(thread, deckID, req.blockRef)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := g.patchBlock(a, req, blockID, ver, uploadedAttachmentID)
	if err != nil {
		return Output{}, err
	}
	newVer := int64(r.Version)
	if g.blockCache != nil && newVer > 0 {
		newContent := derefStr(r.Content)
		if req.hasText && newContent == "" {
			newContent = *req.text
		}
		g.blockCache.RememberBlock(g.sid, thread, deckID, pos, blockID, newVer, newContent)
	}
	out := "ok doc #" + deckID + "." + pos + " v" + strconv.Itoa(r.Version)
	if r.Round > 0 {
		out += fmt.Sprintf(" · round %d", r.Round)
	}
	out += " · thread " + thread
	if replaceNotice != "" {
		out = replaceNotice + "\n" + out
	}
	return Output{Text: g.seenWith(out, thread, deckID, false, r.Warnings), Raw: raw}, nil
}

// docEditRequest: what `odea doc edit` asks for, read and checked.
type docEditRequest struct {
	thread, deckID, blockRef string
	text                     *string
	hasText                  bool
	captions, files          []string
	hasCaption, hasFile      bool
	choices                  []docChoice
	hasChoices               bool
	recommend                *int64  // the recommended choice of the panel; nil when not given
	question                 *string // the document's question; nil when not given
	beside, below            bool
}

func parseDocEdit(a A, rest []string, text *string) (*docEditRequest, error) {
	if len(rest) < 2 || !isPositiveInt(rest[0]) {
		return nil, usage("doc edit requires <thread> <n>[.<block>]",
			"odea doc edit <thread> <n>[.<block>] [--caption L] [--file F] [--choices \"A|B*\"|none] [--beside|--below] [--force] <<'EOF' … EOF")
	}
	req := &docEditRequest{thread: rest[0], text: text}
	var err error
	req.deckID, req.blockRef, err = parseDocTarget(rest[1])
	if err != nil {
		return nil, err
	}
	req.hasText = text != nil && *text != ""
	req.captions = stringSliceArg(a.Any("caption"))
	req.hasCaption = len(req.captions) > 0
	req.files = stringSliceArg(a.Any("file"))
	req.hasFile = len(req.files) > 0
	req.choices, req.hasChoices, err = panelChoices(a)
	if err != nil {
		return nil, err
	}
	if req.choices == nil {
		req.choices = []docChoice{}
	}
	req.beside, req.below = a.Bool("beside"), a.Bool("below")
	req.recommend = strictArgInt64Ptr(a.Any("recommend"))
	if req.question, err = editedQuestionArg(a); err != nil {
		return nil, err
	}
	if req.recommend != nil && req.hasChoices {
		if len(req.choices) == 0 {
			return nil, usage("--recommend with --choices none: a panel without choices recommends nothing",
				"drop --recommend, or give the panel its choices")
		}
		if err := checkRecommend(req.recommend, req.choices, "odea doc edit "+req.thread+" "+rest[1]); err != nil {
			return nil, err
		}
	}
	if a.String("title") != "" {
		return nil, usage("--title goes with doc add: once there, the title is the first line of the panel's text",
			"odea doc edit "+req.thread+" "+rest[1]+" <<'EOF' … EOF, the text starting with ## <title>")
	}
	if req.beside && req.below {
		return nil, usage("--beside and --below are opposites", "keep the one you want")
	}
	if req.question != nil {
		if err := checkQuestionEdit(req); err != nil {
			return nil, err
		}
	}
	if !req.hasText && !req.hasCaption && !req.hasFile && !req.hasChoices && !req.beside && !req.below &&
		req.question == nil && req.recommend == nil {
		return nil, usage("doc edit requires new text on standard input, --caption, --file, --choices, --recommend, --question, --beside or --below",
			"odea doc edit "+req.thread+" "+rest[1]+" <<'EOF' … EOF")
	}
	if len(req.files) > 1 {
		return nil, usage("doc edit accepts at most one --file", "odea doc edit "+req.thread+" "+rest[1]+" --file <path>")
	}
	return req, nil
}

// uploadEditFile: deposits the file of `doc edit --file` and returns the id of the
// attachment created.
func (g *Operations) uploadEditFile(thread, path string) (*int64, error) {
	if g.depositFile == nil {
		return nil, &OperationError{"DepotIndisponible"}
	}
	data, err := ReadFile(path, MaxAttachment)
	if err != nil {
		return nil, err
	}
	ur, err := g.depositFile("/api/v3/threads/"+thread+"/attachments"+
		Q(Param{"name", filepath.Base(path)}, Param{"carrier", "false"}), data)
	if err != nil {
		return nil, err
	}
	var resp apiv3.AttachmentUploadResponse
	if err := decodeContentValue(rawBytesOf(ur), &resp); err != nil {
		return nil, err
	}
	if resp.Attachment.ID > 0 {
		id := resp.Attachment.ID
		return &id, nil
	}
	if id := decodeFieldFromRaw[int64](rawBytesOf(ur), "id"); id > 0 {
		return &id, nil
	}
	return nil, nil
}

func (req *docEditRequest) body(v int64, attachmentID *int64) blockEditRequest {
	body := blockEditRequest{Version: v, Attachment: attachmentID}
	if req.hasText {
		t := *req.text
		body.Content = &t
	}
	if req.hasCaption {
		c := req.captions[0]
		body.Caption = &c
	}
	if req.hasChoices {
		choices := req.choices
		body.Choices = &choices
	}
	body.Recommended = req.recommend
	if req.beside || req.below {
		b := req.beside
		body.Beside = &b
	}
	return body
}

// patchBlock: sends the edit; on a stale version, retries once with the fresh one
// under --force, otherwise refuses with the diff.
func (g *Operations) patchBlock(a A, req *docEditRequest, blockID string, ver int64, attachmentID *int64) (apiv3.BlockEditedResponse, any, error) {
	path := "/api/v3/threads/" + req.thread + "/blocks/" + blockID
	var r apiv3.BlockEditedResponse
	raw, err := g.sendTyped("PATCH", path, req.body(ver, attachmentID), &r)
	if err == nil {
		return r, raw, nil
	}
	var ra *api.Refusal
	if !errors.As(err, &ra) || ra.ErrorName != "stale_version" {
		return r, raw, err
	}
	var curBlock apiv3.BlockResponse
	_, getErr := g.getTyped(path, &curBlock)
	if a.Bool("force") {
		if getErr == nil {
			if curBlock.Version > 0 {
				var retried apiv3.BlockEditedResponse
				retryRaw, retryErr := g.sendTyped("PATCH", path, req.body(int64(curBlock.Version), attachmentID), &retried)
				return retried, retryRaw, retryErr
			}
		}
		return r, raw, err
	}
	why := ra.Why()
	if why == "" {
		why = "block was modified since your last read"
	}
	why = "NOT WRITTEN — " + why
	if getErr == nil && req.hasText {
		if diff := firstTwoDiffLines(derefStr(curBlock.Content), *req.text); len(diff) > 0 {
			why += "\nDiff (server vs your edit, NOT applied):\n" + strings.Join(diff, "\n")
		}
	}
	return apiv3.BlockEditedResponse{}, nil, &local.LocalRefusal{
		Code:     "stale_version",
		Why:      why,
		WhatToDo: "nothing was saved; re-read with odea doc " + req.thread + " " + req.deckID + ", or retry with --force",
	}
}
