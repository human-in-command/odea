// Review decks, made of blocks: assemblage (`travail`, its old name, remains
// as a hidden alias), bloc. A block is designated by its thread and its
// number; it is written without depositing the document again, with the
// version read (--version), mandatory. Remarks on a block (`bloc remarque`,
// text on standard input), and reading shows the block's status (decided by
// the human) and its remarks. `bloc ajouter --fichier <chemin>` drops a file
// directly in the document, without a message in the thread. Sections
// (`bloc ajouter --section`, "══ section #n · Title" at reading, `travail
// lire --section`), `bloc deplacer --avec-blocs` and `bloc restaurer`.
// `bloc ajouter --choix "Oui|Non*"`: the choices of this block. `bloc proposer` (the
// change of another's block); the `proposition` command is in
// proposals.go. `travail lire` shows at the top the document's global
// remarks. `bloc remarque --citation "…"` targets a passage of the block;
// reading shows the quote of each remark ("sur « … »"), and `travail lire`
// shows the remarks of each block under its text. "Resolved": `bloc
// resoudre|rouvrir <fil> <remarque>`, and reading marks "(résolue)" on the
// header of a resolved remark. `bloc remarque --repond <n>` answers remark n
// of this block; the server copies its anchor. The output says the answer,
// or that the target had no passage, and the server's neutral reminder if
// there is one; reading says "sur le même passage que #n". `bloc ajouter
// --section "Titre" --fichier x.png` — the context image carried by the
// section, displayed next to its text.
package operations

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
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
	var r deckPayload
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/decks"+secretOk(a), body, &r)
	if err != nil {
		return Output{}, err
	}
	docID := r.ID.String()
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
	t := "ok deck #" + docID + " \"" + OneLine(r.Title.String(), 100) + "\""
	if len(readyOnes) == 1 {
		t += " · 1 file deposited"
	} else if len(readyOnes) > 1 {
		t += " · " + strconv.Itoa(len(readyOnes)) + " files deposited"
	}
	return Output{Text: t + large(r.Display.String()) + pinMarkText(r.ArchivedAt.String(), r.PinnedAt.String()) + " · thread " + thread + afterChoices(toPyJSONObject(&r)), Raw: raw}, nil
}

func (g *Operations) workList(a A, thread string) (Output, error) {
	var r deckListResp
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}, Param{"archived", zeroArchives(a)}), &r)
	if err != nil {
		return Output{}, err
	}
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		pyD := toPyJSONObject(d)
		line := "#" + d.ID.String() + " \"" + OneLine(d.Title.String(), 100) + "\"" + archiveMarkText(d.ArchivedAt.String()) + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) + " · " +
			formatWho(d.Owner) + " · " + nBlocks(d.BlockCount) + " · " + HM(d.ModifiedAt.String()) + audienceMark(pyD) + humanStateMark(pyD)
		if d.ArchivedAt.String() == "" && d.PinnedAt.String() != "" {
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
	var d deckPayload
	raw, err := g.getTyped("/api/v3/threads/"+thread+"/decks/"+a.String("d")+
		Q(Param{"archived", archives}, Param{"section", a.Any("section")}), &d)
	if err != nil {
		return Output{}, err
	}
	pyD := toPyJSONObject(&d)
	lines := []string{"# " + d.Title.String() + " (deck #" + d.ID.String() + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) + " · " +
		formatWho(d.Owner) + " · " + nBlocks(d.BlockCount) + audienceMark(pyD) + humanStateMark(pyD) + ")"}
	// archived (the human's "I'm done" included), it says so at the top
	if d.ArchivedAt.String() != "" {
		by := ""
		if p := d.ArchivedBy.String(); p != "" {
			by = " by " + p
		}
		lines = append(lines, "archived"+by+" · "+HM(d.ArchivedAt.String())+
			" — read-only; to reopen: odea restore-file "+thread+" deck "+d.ID.String())
	}
	if globals := remarkLines(d.GlobalRemarks); len(globals) > 0 {
		lines = append(append(lines, "", "deck remarks:"), globals...)
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if b.Type.String() == "section" {
			lines = append(lines, "", sectionHeader(b))
			if desc := b.Description.String(); desc != "" {
				lines = append(lines, desc)
			}
			// the attachment the section carries (the context image)
			if b.Attachment.present() {
				lines = append(lines, readAttachment(b))
			}
			lines = append(lines, blockRemarks(b)...)
			continue
		}
		lines = append(append(lines, "", blockHeader(b), blockBody(b)), blockRemarks(b)...)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// sectionHeader: "══ section #409 · Title · v2 · owner", marked if it is
// archived, with its remarks counted as for a block.
func sectionHeader(b *blockPayload) string {
	t := "══ section #" + b.ID.String() + " · " + b.Heading.String() + " · v" +
		b.Version.String() + " · " + formatWho(b.Owner)
	if b.Archived {
		t += " · archived"
	}
	return t + nRemarks(b) + nPropositions(b)
}

func nBlocks(n strictInt) string {
	if v, ok := n.Int64(); ok {
		if v == 1 {
			return "1 block"
		}
		return strconv.FormatInt(v, 10) + " blocks"
	}
	return "0 blocks"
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
func blockHeader(b *blockPayload) string {
	t := "── block #" + b.ID.String() + " · v" + b.Version.String() + blockStatus(b.Status.String(), choiceLabels(b)) + " · " +
		formatWho(b.Owner) + " · " + HM(b.ModifiedAt.String()) + choicesMark(b) + placeMark(b)
	if b.Archived {
		t += " · archived"
	}
	return t + nRemarks(b) + nPropositions(b)
}

func nRemarks(b *blockPayload) string {
	return account(len(b.Remarks), "remark")
}

// nPropositions: the block's open proposals, counted.
func nPropositions(b *blockPayload) string {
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
func blockProposals(b *blockPayload, thread string) []string {
	var ids []string
	for _, x := range b.OpenProposals {
		ids = append(ids, "#"+x.String())
	}
	if len(ids) == 0 {
		return nil
	}
	return []string{"", "open proposals: " + strings.Join(ids, ", ") +
		" (odea proposal read " + thread + " <n>)"}
}

func blockRemarks(b *blockPayload) []string {
	return remarkLines(b.Remarks)
}

// remarkLines: each remark, "── remark #5 · who · HH:MM" (followed by
// "(resolved)" if it is), the passage it targets if any, then its text; those
// of a block or those of the document. A remark on the same passage as an
// earlier one (same anchor: a reply by --reply-to) says so, "· on the same
// passage as #403".
func remarkLines(remarks []remarkItem) []string {
	var lines []string
	firstOne := map[string]string{}
	for i := range remarks {
		r := &remarks[i]
		head := "── remark #" + r.ID.String() + " · " + formatWho(r.By) + " · " + HM(r.At.String())
		if hasRawValue(r.ResolvedAt) {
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
				firstOne[key] = r.ID.String()
			}
			lines = append(lines, c)
		}
		lines = append(lines, r.Body.String())
	}
	return lines
}

// remarkQuote: "on \"the passage\"", followed by "· passage modified" if the
// block has changed and the passage can no longer be found there; nothing
// without an anchor.
func remarkQuote(r *remarkItem) string {
	if r == nil || !hasRawValue(r.Anchor) {
		return ""
	}
	var anchor remarkAnchor
	if json.Unmarshal(r.Anchor, &anchor) != nil {
		return ""
	}
	t := "on \"" + OneLine(anchor.Quote.String(), 1000) + "\""
	if r.AnchorState.String() == "modified" {
		t += " · passage modified"
	}
	return t
}

// blockBody: the text of a text block; "[attachment #43 · name · type] caption"
// for an attachment.
func blockBody(b *blockPayload) string {
	if b.Type.String() != "attachment" {
		return b.Content.String()
	}
	return readAttachment(b)
}

// readAttachment: "[attachment #43 · name · type] caption" — that of an
// attachment block, or the one a section carries.
func readAttachment(b *blockPayload) string {
	p := b.Attachment
	t := "[attachment"
	if p.present() {
		name := p.Name.String()
		if name == "" {
			name = "?"
		}
		typ := p.Type.String()
		if typ == "" {
			typ = "?"
		}
		t += " #" + p.ID.String() + " · " + name + " · " + typ
		if p.Deleted {
			t += " · deleted"
		}
	}
	t += "]"
	if l := b.Caption.String(); l != "" {
		t += " " + l
	}
	return t
}
