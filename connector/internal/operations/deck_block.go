package operations

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
)

type blockMoveRequest struct {
	Version    int64 `json:"version"`
	After      int64 `json:"after"`
	WithBlocks bool  `json:"with_blocks,omitempty"`
}

type blockAddRequest struct {
	Type       string      `json:"type"`
	Content    string      `json:"content,omitempty"`
	Attachment *int64      `json:"attachment,omitempty"`
	Caption    *string     `json:"caption,omitempty"`
	Choices    []docChoice `json:"choices,omitempty"`
	Beside     bool        `json:"beside,omitempty"`
	After      *int64      `json:"after,omitempty"`
	Confirm    bool        `json:"confirm,omitempty"`
}

type blockRemarkAnchor struct {
	Quote string `json:"quote"`
}

type blockRemarkRequest struct {
	Body     string             `json:"body"`
	Anchor   *blockRemarkAnchor `json:"anchor,omitempty"`
	ReplyRef *int64             `json:"reply_ref,omitempty"`
}

// -- block --

func (g *Operations) block(a A, text *string) (Output, error) {
	thread, n, action := a.String("thread"), a.String("n"), a.String("operation")
	if action == "add" {
		return g.blockAdd(a, text)
	}
	if action == "read" {
		return g.blockRead(a)
	}
	if action == "remark" {
		return g.blockRemark(a, text)
	}
	if action == "resolve" || action == "reopen" {
		return g.blockResolve(a, action)
	}
	if action == "propose" {
		return g.blockPropose(a, text)
	}
	ver, hasVer := int64Arg(a.Any("version"))
	if !hasVer {
		return Output{}, usage(action+" requires the read version (--version)",
			"odea block read "+thread+" "+n+" gives the current version; if someone writes in the meantime, Odea refuses (stale_version): re-read, carry over, resend")
	}
	path := "/api/v3/threads/" + thread + "/blocks/" + n
	var body any = versionRequest{Version: ver}
	method := "POST"
	switch action {
	case "edit":
		hasText := text != nil && *text != ""
		hasCaption := a.Has("caption")
		if hasText == hasCaption {
			return Output{}, usage("edit requires the new text (standard input) or --caption, one of the two",
				"odea block edit "+thread+" "+n+" --version 3 <<'EOF' … EOF (text block); --caption \"…\" (attachment block, empty clears it)")
		}
		method = "PATCH"
		editBody := blockEditRequest{Version: ver}
		if hasText {
			t := *text
			editBody.Content = &t
		} else {
			c := a.String("caption")
			editBody.Caption = &c
		}
		body = editBody
		path += secretOk(a)
	case "move":
		after, ok := int64Arg(a.Any("after"))
		if !ok {
			return Output{}, usage("move requires a target: --after <block>, or --after 0 for the top",
				"odea block move "+thread+" "+n+" --after 409 --version 3")
		}
		body = blockMoveRequest{Version: ver, After: after, WithBlocks: a.Bool("with_blocks")}
		path += "/move"
	case "archive":
		path += "/archive"
	case "restore":
		path += "/restore"
	}
	var r blockPayload
	raw, err := g.sendTyped(method, path, body, &r)
	if err != nil {
		return Output{}, err
	}
	t := "ok block #" + r.ID.String() + " v" + r.Version.String()
	switch action {
	case "move":
		t += " · position " + r.Position.String()
	case "archive":
		t = "ok block #" + r.ID.String() + " archived (v" + r.Version.String() + ")"
	case "restore":
		t = "ok block #" + r.ID.String() + " restored (v" + r.Version.String() + ")"
	}
	return Output{Text: t + " · thread " + thread, Raw: raw}, nil
}

func (g *Operations) blockAdd(a A, text *string) (Output, error) {
	thread, doc := a.String("thread"), a.String("n")
	hasText := text != nil && *text != ""
	section := a.String("section") != ""
	choices, _, err := panelChoices(a)
	if err != nil {
		return Output{}, err
	}
	if err := checkBlockAddOptions(a, thread, doc, section, choices); err != nil {
		return Output{}, err
	}
	if a.String("file") != "" && !section {
		if hasText || a.Any("attachment") != nil {
			return Output{}, usage("add takes a single content: --file, --attachment, --section or text (standard input)",
				"odea block add "+thread+" "+doc+" --file screenshot.png --caption \"…\"; text goes in its own block")
		}
		return g.blockFile(a, choices)
	}
	body, early, err := g.blockAddBody(a, thread, doc, text, section)
	if early != nil {
		return *early, err // a section filed with its attachment: its own output, error included
	}
	if err != nil {
		return Output{}, err
	}
	if choices != nil {
		body.Choices = choices
	}
	if a.Bool("beside") {
		body.Beside = true
	}
	if after, ok := int64Arg(a.Any("after")); ok {
		body.After = &after
	}
	// add anyway to an already decided review deck.
	if a.Bool("confirm") {
		body.Confirm = true
	}
	var r blockPayload
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+doc+"/blocks"+secretOk(a), body, &r)
	if err != nil {
		return Output{}, err
	}
	what := "block"
	if r.Type.String() == "section" {
		what = "section"
	}
	return Output{Text: "ok " + what + " #" + r.ID.String() + " v" + r.Version.String() + " · deck #" +
		r.DocumentID.String() + " · position " + r.Position.String() + " · thread " + thread, Raw: raw}, nil
}

// checkBlockAddOptions: the options a section does not take.
func checkBlockAddOptions(a A, thread, doc string, section bool, choices []docChoice) error {
	if section && choices != nil {
		return usage("a section asks no decision: --choices goes on a block below it",
			"odea block add "+thread+" "+doc+" --file screenshot.png --choices \"Keep|Redo*\"")
	}
	if section && a.Bool("beside") {
		return usage("a section spans the width of the deck: --beside goes on a block below it",
			"odea block add "+thread+" "+doc+" --file screenshot.png --beside")
	}
	return nil
}

// blockAddBody: the body of the block or section to add. A section carrying a file is
// filed at once (fileSection): its output comes back as `early`.
func (g *Operations) blockAddBody(a A, thread, doc string, text *string, section bool) (body *blockAddRequest, early *Output, err error) {
	hasText := text != nil && *text != ""
	switch {
	case section:
		if a.String("file") != "" && a.Any("attachment") != nil {
			return nil, nil, usage("a section carries a single attachment: --file <path> (attached to the thread) or --attachment <n> (already attached), not both",
				"odea block add "+thread+" "+doc+" --section \"Context\" --file before.png")
		}
		contents := "## " + a.String("section")
		if hasText {
			contents += "\n\n" + strings.TrimSpace(*text)
		}
		body = &blockAddRequest{Type: "section", Content: contents}
		// the context image — the file attached to the thread, then the
		// section that carries it (displayed next to its text, without a
		// decision, outside the counter).
		if a.String("file") != "" {
			out, err := g.fileSection(a, thread, doc, body)
			return nil, &out, err
		}
		if attID, ok := int64Arg(a.Any("attachment")); ok {
			body.Attachment = &attID
		}
		if a.Any("caption") != nil {
			c := a.String("caption")
			body.Caption = &c
		}
	case hasText && a.Any("attachment") == nil:
		body = &blockAddRequest{Type: "text", Content: *text}
	case !hasText && a.Any("attachment") != nil:
		attID, _ := int64Arg(a.Any("attachment"))
		body = &blockAddRequest{Type: "attachment", Attachment: &attID}
		if a.Any("caption") != nil {
			c := a.String("caption")
			body.Caption = &c
		}
	default:
		return nil, nil, usage("add requires text (standard input), --file or --attachment, one of the three",
			"odea block add "+thread+" "+doc+" <<'EOF' … EOF; or --file screenshot.png --caption \"…\" (deposited in the deck); or --attachment 43 (already attached to the thread)")
	}
	return body, nil, nil
}

// fileSection: the attachment first — the file attached to the thread
// (same route as odea attach) — then the section that carries it. A
// refused attachment does not open the section; a refused section leaves the
// attachment: the output says so, with its number to resume (--attachment n).
func (g *Operations) fileSection(a A, thread, doc string, body *blockAddRequest) (Output, error) {
	if g.depositFile == nil {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	path := a.String("file")
	bytesList, err := ReadFile(path, MaxAttachment)
	if err != nil {
		return Output{}, err
	}
	var secret any
	if a.Bool("secret_ok") {
		secret = "true"
	}
	pr, err := g.depositFile("/api/v3/threads/"+thread+"/attachments"+Q(Param{"name", filepath.Base(path)},
		Param{"allow_secret_like", secret}), bytesList)
	if err != nil {
		return Output{}, err
	}
	var po uploadAttachmentResp
	if err := decodeJSONValue(pr, &po); err != nil {
		return Output{}, err
	}
	var attIDStr, attName string
	if po.Attachment.present() {
		if id, ok := po.Attachment.ID.Int64(); ok {
			body.Attachment = &id
		}
		attIDStr = po.Attachment.ID.String()
		attName = po.Attachment.Name.String()
	}
	if a.Any("caption") != nil {
		c := a.String("caption")
		body.Caption = &c
	}
	if after, ok := int64Arg(a.Any("after")); ok {
		body.After = &after
	}
	if a.Bool("confirm") {
		body.Confirm = true
	}
	var r blockPayload
	rawSection, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks/"+doc+"/blocks"+secretOk(a), body, &r)
	if err != nil {
		var ra *api.Refusal
		if errors.As(err, &ra) {
			return Output{Text: "attachment #" + attIDStr + " " + attName + " attached to thread " + thread +
				"; the section was not created:\n" + AgoraRefusal(ra) + Hint(ra, a) +
				"\n— resume: odea block add " + thread + " " + doc + " --section \"…\" --attachment " + attIDStr,
				Raw: struct {
					Piece any `json:"piece"`
				}{Piece: pr}, Code: grammar.REFUSAL}, nil
		}
		return Output{}, err
	}
	var pID, pName string
	var size int
	if r.Attachment.present() {
		pID = r.Attachment.ID.String()
		pName = r.Attachment.Name.String()
		size, _ = r.Attachment.Size.Int()
	}
	return Output{Text: "ok section #" + r.ID.String() + " v" + r.Version.String() + " · file #" +
		pID + " " + pName + " · " + readableSize(size) + " · deck #" +
		r.DocumentID.String() + " · position " + r.Position.String() + " · thread " + thread,
		Raw: struct {
			Piece   any `json:"piece"`
			Section any `json:"section"`
		}{Piece: pr, Section: rawSection}}, nil
}

// blockFile: the file read by the connector, dropped directly in the
// document (an attachment without a carrier message, and its block); the
// thread receives a grouped line that wakes nobody.
func (g *Operations) blockFile(a A, choices []docChoice) (Output, error) {
	if g.depositFile == nil {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	thread, doc, path := a.String("thread"), a.String("n"), a.String("file")
	bytesList, err := ReadFile(path, MaxAttachment)
	if err != nil {
		return Output{}, err
	}
	var secret, confirm, wireChoices, beside any
	if a.Bool("beside") {
		beside = "true"
	}
	if choices != nil {
		wireChoices = marshalChoicesWire(choices)
	}
	if a.Bool("secret_ok") {
		secret = "true"
	}
	if a.Bool("confirm") {
		confirm = "true"
	}
	raw, err := g.depositFile("/api/v3/threads/"+thread+"/decks/"+doc+"/files"+Q(Param{"name", filepath.Base(path)},
		Param{"caption", a.Any("caption")}, Param{"after", a.Any("after")}, Param{"choices", wireChoices}, Param{"beside", beside},
		Param{"allow_secret_like", secret}, Param{"confirm", confirm}), bytesList)
	if err != nil {
		return Output{}, err
	}
	var o blockFileResp
	if err := decodeJSONValue(raw, &o); err != nil {
		return Output{}, err
	}
	var bID, bVer, bDocID, bPos, pID, pName string
	var size int
	if o.Block.present() {
		bID = o.Block.ID.String()
		bVer = o.Block.Version.String()
		bDocID = o.Block.DocumentID.String()
		bPos = o.Block.Position.String()
		if o.Block.Attachment.present() {
			pID = o.Block.Attachment.ID.String()
			pName = o.Block.Attachment.Name.String()
			size, _ = o.Block.Attachment.Size.Int()
		}
	}
	t := "ok block #" + bID + " v" + bVer + " · file #" + pID + " " +
		pName + " · " + readableSize(size) + " · deck #" + bDocID +
		" · position " + bPos + " · thread " + thread
	if o.Line.present() && o.Line.ID.String() != "" {
		t += " (thread line #" + o.Line.ID.String()
		if o.Line.Grouped {
			t += ", grouped"
		}
		t += ")"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) blockRemark(a A, text *string) (Output, error) {
	thread, n := a.String("thread"), a.String("n")
	if text == nil || *text == "" {
		return Output{}, usage("remark requires text (standard input)",
			"odea block remark "+thread+" "+n+" <<'EOF' … EOF")
	}
	body := blockRemarkRequest{Body: *text}
	if a.Any("quote") != nil {
		body.Anchor = &blockRemarkAnchor{Quote: a.String("quote")}
	}
	if rt, ok := int64Arg(a.Any("reply_to")); ok {
		body.ReplyRef = &rt
	}
	var r blockRemarkResp
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/blocks/"+n+"/remarks"+secretOk(a), body, &r)
	if err != nil {
		return Output{}, err
	}
	var remID string
	if r.Remark.present() {
		remID = r.Remark.ID.String()
	}
	t := "ok remark #" + remID + " on block #" + r.BlockID.String()
	if a.Any("quote") != nil {
		t += " (passage quoted)"
	}
	if a.Any("reply_to") != nil && r.AnchorResumed {
		t += " (reply to #" + argString(a.Any("reply_to")) + ", on its passage)"
	}
	if who := r.Woken.String(); who != "" {
		t += " · " + who + " notified"
	}
	t += " · thread " + thread
	// the targeted remark without an anchor, then the server's neutral
	// reminder.
	if a.Any("reply_to") != nil && !r.AnchorResumed {
		t += "\n#" + argString(a.Any("reply_to")) + " does not quote a passage: reply without anchor"
	}
	if r.Reminder.present() {
		t += "\nreminder: " + r.Reminder.Text.String()
	}
	return Output{Text: t, Raw: raw}, nil
}

// blockResolve: resolves or reopens remark n; already in that state, Odea
// changes nothing and the output says so.
func (g *Operations) blockResolve(a A, action string) (Output, error) {
	thread, n := a.String("thread"), a.String("n")
	route := "resolve"
	if action == "reopen" {
		route = "reopen"
	}
	var r blockRemarkResp
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/remarks/"+n+"/"+route, nil, &r)
	if err != nil {
		return Output{}, err
	}
	done, already := "resolved", "resolved"
	if action == "reopen" {
		done, already = "reopened", "open"
	}
	var remID string
	if r.Remark.present() {
		remID = r.Remark.ID.String()
	}
	t := "ok remark #" + remID + " " + done
	if r.Already {
		t = "remark #" + n + " already " + already + ": nothing changed"
	}
	return Output{Text: t + " · thread " + thread, Raw: raw}, nil
}

func (g *Operations) blockRead(a A) (Output, error) {
	path := "/api/v3/threads/" + a.String("thread") + "/blocks/" + a.String("n")
	if !a.Bool("versions") {
		var b blockPayload
		raw, err := g.getTyped(path, &b)
		if err != nil {
			return Output{}, err
		}
		lines := append([]string{blockHead(&b), blockBody(&b)}, blockRemarks(&b)...)
		lines = append(lines, blockProposals(&b, a.String("thread"))...)
		return Output{Text: attached(lines), Raw: raw}, nil
	}
	var r blockVersionsResp
	raw, err := g.getTyped(path+"/versions", &r)
	if err != nil {
		return Output{}, err
	}
	b := r.Block
	if !b.present() {
		b = &blockPayload{}
	}
	versions := r.Versions
	if len(versions) == 0 {
		versions = r.Items
	}
	lines := []string{blockHead(b)}
	for i := range versions {
		v := &versions[i]
		t := "── v" + v.Version.String() + " · " + v.Operation.String() + " · " + formatWho(v.By) + " · " + HM(v.At.String())
		if p, ok := v.Position.Int64(); ok {
			t += " · position " + strconv.FormatInt(p, 10)
		}
		if v.Archived {
			t += " · archived"
		}
		if v.Operation.String() == "status" {
			t += blockStatus(v.Status.String(), nil)
		}
		if p := v.Proposal.String(); p != "" {
			t += " · proposal #" + p
		}
		body := v.Content.String()
		if body == "" {
			att := v.Attachment.String()
			if att == "" {
				att = v.PieceID.String()
			}
			if att == "" {
				att = "?"
			}
			body = "[attachment #" + att + "] " + v.Caption.String()
		}
		lines = append(lines, "", t, body)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// blockHead: "block #412 · v3 · text · to review · deck #7 · owner · modified
// HH:MM by …".
func blockHead(b *blockPayload) string {
	t := "block #" + b.ID.String() + " · v" + b.Version.String() + " · " + b.Type.String() + blockStatus(b.Status.String(), choiceLabels(b)) + choicesMark(b) + " · deck #" +
		b.DocumentID.String() + " · " + formatWho(b.Owner) + " · modified " + HM(b.ModifiedAt.String()) +
		" by " + formatWho(b.ModifiedBy)
	if b.Archived {
		t += " · archived"
	}
	return t
}
