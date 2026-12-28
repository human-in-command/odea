// Review decks, made of blocks: assemblage (`travail`, its old name, remains
// as a hidden alias), bloc.
package operations

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type deckOpenRequest struct {
	Title    string  `json:"title"`
	Audience string  `json:"audience,omitempty"`
	Display  *string `json:"display,omitempty"`
	Pinned   bool    `json:"pinned,omitempty"`
}

// -- review deck --

func (g *Operations) work(a A, _ *string) (Output, error) {
	thread := a.String("thread")
	switch a.String("operation") {
	case "open":
		return g.workOpen(a, thread)
	case "list":
		return g.workList(a, thread)
	default:
		return g.workRead(a, thread)
	}
}

func (g *Operations) workOpen(a A, thread string) (Output, error) {
	if a.String("title") == "" {
		return Output{}, usage("open requires a title", "odea deck open "+thread+" --title \"Test plan\"")
	}
	body := deckOpenRequest{Title: a.String("title")}
	dest, err := askedAudience(a, "odea deck open")
	if err != nil {
		return Output{}, err
	}
	if ds, ok := dest.(string); ok {
		body.Audience = ds
	}
	if a.Any("display") != nil {
		d := a.String("display")
		body.Display = &d
	}
	if a.Bool("pin") {
		body.Pinned = true
	}
	// pre-read the requested files at opening so as to fail before
	// creating an empty review deck if a path is invalid.
	files := stringSliceArg(a.Any("file"))
	type readyAttachment struct {
		name      string
		bytesList []byte
	}
	var readyOnes []readyAttachment
	if len(files) > 0 {
		if g.depositFile == nil {
			return Output{}, &OperationError{"DepotIndisponible"}
		}
		for _, path := range files {
			bytesList, err := ReadFile(path, MaxAttachment)
			if err != nil {
				return Output{}, err
			}
			readyOnes = append(readyOnes, readyAttachment{name: filepath.Base(path), bytesList: bytesList})
		}
	}
	var r apiv3.DeckResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks"+secretOk(a), body, &r)
	if err != nil {
		return Output{}, err
	}
	docID := strconv.FormatInt(r.ID, 10)
	var secret any
	if a.Bool("secret_ok") {
		secret = "true"
	}
	for _, p := range readyOnes {
		if _, err := g.depositFile("/api/v3/threads/"+thread+"/decks/"+docID+"/files"+
			Q(Param{"name", p.name}, Param{"allow_secret_like", secret}), p.bytesList); err != nil {
			return Output{}, err
		}
	}
	t := "ok deck #" + docID + " \"" + OneLine(r.Title, 100) + "\""
	if len(readyOnes) == 1 {
		t += " · 1 file deposited"
	} else if len(readyOnes) > 1 {
		t += " · " + strconv.Itoa(len(readyOnes)) + " files deposited"
	}
	disp := decodeFieldFromRaw[string](rawBytesOf(raw), "display")
	return Output{Text: t + large(disp) + pinMarkText(derefStr(r.ArchivedAt), derefStr(r.PinnedAt)) + " · thread " + thread + afterChoices(audienceFromDeck(&r, rawBytesOf(raw))), Raw: raw}, nil
}

func (g *Operations) workList(a A, thread string) (Output, error) {
	var r apiv3.DeckListResponse
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}, Param{"archived", zeroArchives(a)}), &r)
	if err != nil {
		return Output{}, err
	}
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		archivedAt := derefStr(d.ArchivedAt)
		pinnedAt := derefStr(d.PinnedAt)
		line := "#" + strconv.FormatInt(d.ID, 10) + " \"" + OneLine(d.Title, 100) + "\"" + archiveMarkText(archivedAt) + pinMarkText(archivedAt, pinnedAt) + " · " +
			formatWho(d.Owner) + " · " + nBlocks(d.BlockCount) + " · " + g.hourMinute(d.ModifiedAt) + audienceMark(audienceFromDeckListItem(d)) + humanStateMark(&d.HumanState, g.tzLocation())
		if archivedAt == "" && pinnedAt != "" {
			pins = append(pins, line)
		} else {
			others = append(others, line)
		}
	}
	lines := append(pins, others...)
	if len(lines) == 0 {
		return Output{Text: "no decks", Raw: raw}, nil
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) workRead(a A, thread string) (Output, error) {
	if a.Any("d") == nil {
		return Output{}, usage("read requires the deck number", "odea deck read "+thread+" <n> (list: odea deck list "+thread+")")
	}
	var archives any
	if a.Bool("archived") {
		archives = "true"
	}
	var d apiv3.DeckDetailResponse
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+a.String("d")+
		Q(Param{"archived", archives}, Param{"section", a.Any("section")}), &d)
	if err != nil {
		return Output{}, err
	}
	archivedAt := derefStr(d.ArchivedAt)
	pinnedAt := derefStr(d.PinnedAt)
	deckIDStr := strconv.FormatInt(d.ID, 10)
	var hs *apiv3.DocumentHumanState
	if d.HumanState.State != "" {
		hs = &d.HumanState
	}
	lines := []string{"# " + d.Title + " (deck #" + deckIDStr + pinMarkText(archivedAt, pinnedAt) + " · " +
		formatWho(d.Owner) + " · " + nBlocks(d.BlockCount) + audienceMark(audienceFromDeck(&d.DeckResponse, rawBytesOf(raw))) + humanStateMark(hs, g.tzLocation()) + ")"}
	// archived (the human's "I'm done" included), it says so at the top
	if archivedAt != "" {
		by := ""
		if p := derefStr(d.ArchivedBy); p != "" {
			by = " by " + p
		}
		lines = append(lines, "archived"+by+" · "+g.hourMinute(archivedAt)+
			" — read-only; to reopen: odea restore-file "+thread+" deck "+deckIDStr)
	}
	loc := g.tzLocation()
	if globals := remarkLines(d.GlobalRemarks, loc); len(globals) > 0 {
		lines = append(append(lines, "", "deck remarks:"), globals...)
	}
	blocks := deckBlocks(&d.DeckResponse)
	for i := range blocks {
		b := &blocks[i]
		if b.Type == apiv3.BlockTypeSection {
			lines = append(lines, "", sectionHeader(b))
			if desc := derefStr(b.Description); desc != "" {
				lines = append(lines, desc)
			}
			// the attachment the section carries (the context image)
			if b.Attachment != nil {
				lines = append(lines, readAttachment(b))
			}
			lines = append(lines, blockRemarks(b, loc)...)
			continue
		}
		lines = append(append(lines, "", blockHeader(b, loc), blockBody(b)), blockRemarks(b, loc)...)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// sectionHeader: "══ section #409 · Title · v2 · owner", marked if it is
// archived, with its remarks counted as for a block.
func sectionHeader(b *apiv3.BlockResponse) string {
	t := "══ section #" + strconv.FormatInt(b.ID, 10) + " · " + derefStr(b.Heading) + " · v" +
		strconv.Itoa(b.Version) + " · " + formatWho(b.Owner)
	if b.Archived {
		t += " · archived"
	}
	return t + nRemarks(b) + nPropositions(b)
}

func nBlocks(n int) string {
	if n == 1 {
		return "1 block"
	}
	return strconv.Itoa(n) + " blocks"
}

func secretOk(a A) string {
	var p any
	if a.Bool("secret_ok") {
		p = "true"
	}
	return Q(Param{"allow_secret_like", p})
}

// blockHeader: "── block #412 · v3 · to review · owner · HH:MM", marked if it
// is archived, with the number of its remarks (read by odea block read).
func blockHeader(b *apiv3.BlockResponse, loc *time.Location) string {
	t := "── block #" + strconv.FormatInt(b.ID, 10) + " · v" + strconv.Itoa(b.Version) + blockStatus(derefStr(b.Status), choiceLabels(b)) + " · " +
		formatWho(b.Owner) + " · " + HM(b.ModifiedAt, loc) + choicesMark(b) + placeMark(b)
	if b.Archived {
		t += " · archived"
	}
	return t + nRemarks(b) + nPropositions(b)
}

func nRemarks(b *apiv3.BlockResponse) string {
	return account(len(b.Remarks), "remark")
}

// nPropositions: the block's open proposals, counted.
func nPropositions(b *apiv3.BlockResponse) string {
	return account(len(b.OpenProposals), "proposal")
}

func account(n int, what string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " · 1 " + what
	default:
		return " · " + strconv.Itoa(n) + " " + what + "s"
	}
}

// statusTexts: the status of a block as it reads.
var statusTexts = map[string]string{"to_review": "to review", "kept": "kept", "discarded": "discarded",
	"to_redo": "to redo"}

// blockStatus: "· to redo", nothing if the block carries none. A key outside
// the earlier statuses takes the label of the choice (`labels`), otherwise
// reads as is.
func blockStatus(st string, labels map[string]string) string {
	if st == "" {
		return ""
	}
	if l, ok := statusTexts[st]; ok {
		st = l
	} else if l, ok := labels[st]; ok {
		st = l
	}
	return " · " + st
}

// blockProposals: "open proposals: #15, #16", and how to read them; nothing
// if there are none.
func blockProposals(b *apiv3.BlockResponse, thread string) []string {
	var ids []string
	for _, x := range b.OpenProposals {
		ids = append(ids, "#"+strconv.FormatInt(x, 10))
	}
	if len(ids) == 0 {
		return nil
	}
	return []string{"", "open proposals: " + strings.Join(ids, ", ") +
		" (odea proposal read " + thread + " <n>)"}
}

func blockRemarks(b *apiv3.BlockResponse, loc *time.Location) []string {
	return remarkLines(b.Remarks, loc)
}

// remarkLines: each remark, "── remark #5 · who · HH:MM" (followed by
// "(resolved)" if it is), the passage it targets if any, then its text; those
// of a block or those of the document. A remark on the same passage as an
// earlier one (same anchor: a reply by --reply-to) says so, "· on the same
// passage as #403".
func remarkLines(remarks []apiv3.RemarkResponse, loc *time.Location) []string {
	var lines []string
	firstOne := map[string]string{}
	for i := range remarks {
		r := &remarks[i]
		rID := strconv.FormatInt(r.ID, 10)
		head := "── remark #" + rID + " · " + formatWho(r.By) + " · " + HM(r.At, loc)
		if derefStr(r.ResolvedAt) != "" {
			head += " (resolved)"
		}
		lines = append(lines, "", head)
		if c := remarkQuote(r); c != "" {
			var buf bytes.Buffer
			key := string(r.Anchor)
			if json.Compact(&buf, r.Anchor) == nil {
				key = buf.String()
			}
			if n, ok := firstOne[key]; ok {
				c += " · on the same passage as #" + n
			} else {
				firstOne[key] = rID
			}
			lines = append(lines, c)
		}
		lines = append(lines, r.Body)
	}
	return lines
}

// remarkQuote: "on \"the passage\"", followed by "· passage modified" if the
// block has changed and the passage can no longer be found there; nothing
// without an anchor.
func remarkQuote(r *apiv3.RemarkResponse) string {
	if r == nil || !hasRawValue(r.Anchor) {
		return ""
	}
	var anchor remarkAnchor
	if json.Unmarshal(r.Anchor, &anchor) != nil {
		return ""
	}
	t := "on \"" + OneLine(anchor.Quote, 1000) + "\""
	if r.AnchorState != nil && *r.AnchorState == apiv3.RemarkAnchorStateModified {
		t += " · passage modified"
	}
	return t
}

// blockBody: the text of a text block; "[attachment #43 · name · type] caption"
// for an attachment.
func blockBody(b *apiv3.BlockResponse) string {
	if b.Type != apiv3.BlockTypeAttachment {
		return derefStr(b.Content)
	}
	return readAttachment(b)
}

// readAttachment: "[attachment #43 · name · type] caption" — that of an
// attachment block, or the one a section carries.
func readAttachment(b *apiv3.BlockResponse) string {
	p := b.Attachment
	t := "[attachment"
	if p != nil {
		name := p.Name
		if name == "" {
			name = "?"
		}
		typ := p.Type
		if typ == "" {
			typ = "?"
		}
		t += " #" + strconv.FormatInt(p.ID, 10) + " · " + name + " · " + typ
		if p.Deleted {
			t += " · deleted"
		}
	}
	t += "]"
	if l := derefStr(b.Caption); l != "" {
		t += " " + l
	}
	return t
}
