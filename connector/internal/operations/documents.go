// The document operations: documents, document, deposit.
package operations

import (
	"errors"
	"strconv"

	"odea/connector/internal/api"
	"odea/shared/apiv3"
)

type documentDepositRequest struct {
	Title    string  `json:"title"`
	Content  *string `json:"content"`
	Display  *string `json:"display,omitempty"`
	Audience string  `json:"audience,omitempty"`
	Pinned   bool    `json:"pinned,omitempty"`
}

type documentReplaceRequest struct {
	Content *string `json:"content"`
	Title   *string `json:"title,omitempty"`
	Pinned  bool    `json:"pinned,omitempty"`
}

type displayRequest struct {
	Display string `json:"display"`
}

// -- documents --

func (g *Operations) documents(a A, _ *string) (Output, error) {
	filter, err := audienceFilter(a, "odea documents")
	if err != nil {
		return Output{}, err
	}
	var r documentListResp
	raw, err := g.getTyped("/api/v3/threads/"+a.String("thread")+"/documents"+Q(Param{"limit", 200}, Param{"archived", zeroArchives(a)}), &r)
	if err != nil {
		return Output{}, err
	}
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		pyD := toPyJSONObject(d)
		if !audienceGuard(pyD, filter) {
			continue
		}
		line := "#" + d.ID.String() + " \"" + OneLine(d.Title.String(), 100) + "\"" + archiveMarkText(d.ArchivedAt.String()) + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) + " · " +
			formatWho(d.Author) + " · " + HM(d.CreatedAt.String()) + versionMarkVal(d.Version, 2) + audienceMark(pyD) + humanStateMark(pyD)
		if d.ArchivedAt.String() == "" && d.PinnedAt.String() != "" {
			pins = append(pins, line)
		} else {
			others = append(others, line)
		}
	}
	lines := append(pins, others...)
	t := attached(lines)
	if t == "" {
		t = "no documents"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) resolveLegacyDocumentDeck(thread, legacyDocID string) (string, error) {
	var r deckListResp
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}), &r); err != nil {
		return "", err
	}
	for i := range r.Items {
		d := &r.Items[i]
		if d.LegacyDocumentID.String() != "" && d.LegacyDocumentID.String() == legacyDocID {
			return d.ID.String(), nil
		}
	}
	return "", nil
}

func (g *Operations) document(a A, _ *string) (Output, error) {
	var d documentItem
	raw, err := g.getTyped("/api/v3/threads/"+a.String("thread")+"/documents/"+a.String("d"), &d)
	if err != nil {
		var ra *api.Refusal
		if errors.As(err, &ra) && ra.Code == 404 {
			if deckID, rerr := g.resolveLegacyDocumentDeck(a.String("thread"), a.String("d")); rerr == nil && deckID != "" {
				return g.docRead(a.String("thread"), deckID)
			}
		}
		return Output{}, err
	}
	pyD := toPyJSONObject(&d)
	return Output{Text: "# " + d.Title.String() + " (document #" + d.ID.String() + versionMarkVal(d.Version, 1) + pinMarkText(d.ArchivedAt.String(), d.PinnedAt.String()) + " · " + formatWho(d.Author) + " · " +
		HM(d.CreatedAt.String()) + audienceMark(pyD) + humanStateMark(pyD) + ")\n" + d.Content.String(), Raw: raw}, nil
}

func (g *Operations) deposit(a A, text *string) (Output, error) {
	if a.Any("replaces") != nil {
		return g.replace(a, text)
	}
	if a.Any("title") == nil {
		return Output{}, usage("--title is missing",
			"odea deposit: --title is required for a new document; --replaces <d> deposits a new version without a title")
	}
	var p any
	if a.Bool("secret_ok") {
		p = "true"
	}
	dest, err := askedAudience(a, "odea deposit")
	if err != nil {
		return Output{}, err
	}
	body := documentDepositRequest{
		Title:   a.String("title"),
		Content: text,
	}
	if a.Any("display") != nil {
		d := a.String("display")
		body.Display = &d
	}
	if ds, ok := dest.(string); ok {
		body.Audience = ds
	}
	if a.Bool("pin") {
		body.Pinned = true
	}
	var r documentItem
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+a.String("thread")+"/documents"+Q(Param{"allow_secret_like", p}), body, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok document #" + r.ID.String() + " \"" + OneLine(r.Title.String(), 100) + "\"" +
		large(r.Display.String()) + pinMarkText(r.ArchivedAt.String(), r.PinnedAt.String()) + " · thread " + a.String("thread") + afterChoices(toPyJSONObject(&r)), Raw: raw}, nil
}

// replace: odea deposit --replaces <d> — a new version of document <d>,
// which keeps its number; --title renames it. Yours only (the server refuses
// otherwise: pas_proprietaire). What the deposit decides (display,
// recipient) does not change with a version: refused before any send.
func (g *Operations) replace(a A, text *string) (Output, error) {
	for _, o := range []struct{ name, flag string }{
		{"note", "--note"}, {"for_human", "--for-human"}, {"display", "--display"},
	} {
		if a.Bool(o.name) || (o.name == "display" && a.Any("display") != nil) {
			return Output{}, usage(o.flag+" cannot be used with --replaces",
				"odea deposit --replaces: a version keeps the document's audience and display; "+
					o.flag+" is set when depositing a new document")
		}
	}
	body := documentReplaceRequest{Content: text}
	if a.Any("title") != nil {
		t := a.String("title")
		body.Title = &t
	}
	if a.Bool("pin") {
		body.Pinned = true
	}
	var r documentItem
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+a.String("thread")+"/documents/"+a.String("replaces")+"/version", body, &r)
	if err != nil {
		var ra *api.Refusal
		if errors.As(err, &ra) && ra.Code == 404 {
			if deckID, rerr := g.resolveLegacyDocumentDeck(a.String("thread"), a.String("replaces")); rerr == nil && deckID != "" {
				return g.docEdit(A{}, []string{a.String("thread"), deckID}, text)
			}
		}
		return Output{}, err
	}
	output := "ok document #" + r.ID.String() + " v" + r.Version.String() + pinMarkText(r.ArchivedAt.String(), r.PinnedAt.String()) + " · thread " + a.String("thread")
	if r.Unchanged {
		return Output{Text: output + " · unchanged (same title, same text: nothing written)", Raw: raw}, nil
	}
	switch r.Audience.String() {
	case "human":
		output += " (" + humanName(toPyJSONObject(&r)) + " will see it modified)"
	case "agents":
		output += " (agent note)"
	}
	return Output{Text: output, Raw: raw}, nil
}

// versionMarkVal: "· v3" when the document is at version `since` or later (a
// list does not say v1, reading a document does); nothing without a version
// (an older server).
func versionMarkVal(v strictInt, since int) string {
	n, ok := v.Int()
	if !ok || n < since {
		return ""
	}
	return " · v" + strconv.Itoa(n)
}

// -- display --

// large: "· large" when the send is displayed large in the thread;
// nothing for inline, the ordinary display.
func large(v string) string {
	if v == "large" {
		return " · large"
	}
	return ""
}

// display: the agent's default, read (without a value) or set.
func (g *Operations) display(a A, _ *string) (Output, error) {
	if a.Any("value") == nil {
		var r apiv3.DisplayPreferenceResponse
		raw, err := g.getTyped("/api/v3/me/display", &r)
		if err != nil {
			return Output{}, err
		}
		return Output{Text: "default display: " + string(r.Display), Raw: raw}, nil
	}
	var r apiv3.DisplayPreferenceResponse
	raw, err := g.sendTyped("PUT", "/api/v3/me/display", displayRequest{Display: a.String("value")}, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok default display: " + string(r.Display), Raw: raw}, nil
}

// archiveMarkText: "(archived)" when the list carries a date.
func archiveMarkText(archivedAt string) string {
	if archivedAt != "" {
		return " (archived)"
	}
	return ""
}

// pinMarkText: "· 📌 pinned" when the document is live and pinned.
func pinMarkText(archivedAt, pinnedAt string) string {
	if archivedAt == "" && pinnedAt != "" {
		return " · 📌 pinned"
	}
	return ""
}

// zeroArchives: `?archived=0` when --no-archived is set, nothing
// otherwise.
func zeroArchives(a A) any {
	if a.Bool("no_archived") {
		return "0"
	}
	return nil
}

// archiveDoc and restoreDoc: a POST without a body on the
// Markdown document or the review deck. Any participant. Nothing is erased.
// The server returns the document; an operation already done returns 200.
// The state is read first, to tell "archived" from "already archived".
func (g *Operations) archiveDoc(a A, _ *string) (Output, error) {
	return g.setArchive(a, "archiver")
}

func (g *Operations) restoreDoc(a A, _ *string) (Output, error) {
	return g.setArchive(a, "restaurer")
}

func (g *Operations) setArchive(a A, action string) (Output, error) {
	path := archivePath(a)
	var before documentItem
	if _, err := g.getTyped(path, &before); err != nil {
		return Output{}, err
	}
	already := before.ArchivedAt.String() != ""
	var r documentItem
	raw, err := g.sendTyped("POST", path+"/"+routeAction[action], nil, &r)
	if err != nil {
		return Output{}, err
	}
	title := OneLine(r.Title.String(), 100)
	switch {
	case action == "archiver" && already:
		return Output{Text: "already archived", Raw: raw}, nil
	case action == "archiver":
		return Output{Text: "\"" + title + "\" archived", Raw: raw}, nil
	case already:
		return Output{Text: "\"" + title + "\" restored", Raw: raw}, nil
	default:
		return Output{Text: "already restored", Raw: raw}, nil
	}
}

func archivePath(a A) string {
	kind := "documents"
	if a.String("kind") == "deck" {
		kind = "decks"
	}
	return "/api/v3/threads/" + a.String("thread") + "/" + kind + "/" + a.String("n")
}

// routeAction: the path segment of each archive and pin action.
var routeAction = map[string]string{"archiver": "archive", "restaurer": "restore",
	"epingler": "pin", "desepingler": "unpin"}

// pinDoc and unpinDoc: a POST without a body on the
// live Markdown document or review deck of the thread. Any participant.
func (g *Operations) pinDoc(a A, _ *string) (Output, error) {
	return g.setPin(a, "epingler")
}

func (g *Operations) unpinDoc(a A, _ *string) (Output, error) {
	return g.setPin(a, "desepingler")
}

func (g *Operations) setPin(a A, action string) (Output, error) {
	path := archivePath(a)
	var before documentItem
	if _, err := g.getTyped(path, &before); err != nil {
		return Output{}, err
	}
	already := before.PinnedAt.String() != ""
	var r documentItem
	raw, err := g.sendTyped("POST", path+"/"+routeAction[action], nil, &r)
	if err != nil {
		return Output{}, err
	}
	title := OneLine(r.Title.String(), 100)
	switch {
	case action == "epingler" && already:
		return Output{Text: "already pinned", Raw: raw}, nil
	case action == "epingler":
		return Output{Text: "\"" + title + "\" pinned (📌 given to read at handoffs)", Raw: raw}, nil
	case already:
		return Output{Text: "\"" + title + "\" unpinned", Raw: raw}, nil
	default:
		return Output{Text: "already unpinned", Raw: raw}, nil
	}
}
