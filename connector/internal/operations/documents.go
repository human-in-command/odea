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
	var r apiv3.DocumentListResponse
	raw, err := g.getTyped("/api/v3/threads/"+a.String("thread")+"/documents"+Q(Param{"limit", 200}, Param{"archived", zeroArchives(a)}), &r)
	if err != nil {
		return Output{}, err
	}
	var pins, others []string
	for i := range r.Items {
		d := &r.Items[i]
		aud := audienceFromDocListItem(d)
		if !audienceGuard(aud, filter) {
			continue
		}
		archivedAt := derefStr(d.ArchivedAt)
		pinnedAt := derefStr(d.PinnedAt)
		line := "#" + strconv.FormatInt(d.ID, 10) + " \"" + OneLine(d.Title, 100) + "\"" + archiveMarkText(archivedAt) + pinMarkText(archivedAt, pinnedAt) + " · " +
			formatWho(d.Author) + " · " + g.hourMinute(d.CreatedAt) + versionMarkVal(d.Version, 2) + audienceMark(aud) + humanStateMark(&d.HumanState, g.tzLocation())
		if archivedAt == "" && pinnedAt != "" {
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
	var r apiv3.DeckListResponse
	if _, err := g.getTyped("/api/v3/threads/"+thread+"/decks"+Q(Param{"limit", 200}), &r); err != nil {
		return "", err
	}
	for i := range r.Items {
		d := &r.Items[i]
		if d.LegacyDocumentID != nil && strconv.FormatInt(*d.LegacyDocumentID, 10) == legacyDocID {
			return strconv.FormatInt(d.ID, 10), nil
		}
	}
	return "", nil
}

func (g *Operations) document(a A, _ *string) (Output, error) {
	var d apiv3.DocumentDetailResponse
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
	archivedAt := derefStr(d.ArchivedAt)
	pinnedAt := derefStr(d.PinnedAt)
	var hs *apiv3.DocumentHumanState
	if d.HumanState.State != "" {
		hs = &d.HumanState
	}
	return Output{Text: "# " + d.Title + " (document #" + strconv.FormatInt(d.ID, 10) + versionMarkVal(d.Version, 1) + pinMarkText(archivedAt, pinnedAt) + " · " + formatWho(d.Author) + " · " +
		g.hourMinute(d.CreatedAt) + audienceMark(audienceFromDoc(&d.DocumentResponse, rawBytesOf(raw))) + humanStateMark(hs, g.tzLocation()) + ")\n" + derefStr(d.Content), Raw: raw}, nil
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
	var r apiv3.DocumentResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+a.String("thread")+"/documents"+Q(Param{"allow_secret_like", p}), body, &r)
	if err != nil {
		return Output{}, err
	}
	disp := decodeFieldFromRaw[string](rawBytesOf(raw), "display")
	return Output{Text: "ok document #" + strconv.FormatInt(r.ID, 10) + " \"" + OneLine(r.Title, 100) + "\"" +
		large(disp) + pinMarkText(derefStr(r.ArchivedAt), derefStr(r.PinnedAt)) + " · thread " + a.String("thread") + afterChoices(audienceFromDoc(&r, rawBytesOf(raw))), Raw: raw}, nil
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
	var r apiv3.DocumentReplaceResponse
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
	output := "ok document #" + strconv.FormatInt(r.ID, 10) + " v" + strconv.Itoa(r.Version) + pinMarkText(derefStr(r.ArchivedAt), derefStr(r.PinnedAt)) + " · thread " + a.String("thread")
	if r.Unchanged {
		return Output{Text: output + " · unchanged (same title, same text: nothing written)", Raw: raw}, nil
	}
	switch r.Audience {
	case apiv3.DocumentAudienceHuman:
		output += " (" + humanName(audienceFromDoc(&r.DocumentResponse, rawBytesOf(raw))) + " will see it modified)"
	case apiv3.DocumentAudienceAgents:
		output += " (agent note)"
	}
	return Output{Text: output, Raw: raw}, nil
}

// versionMarkVal: "· v3" when the document is at version `since` or later (a
// list does not say v1, reading a document does); nothing without a version
// (an older server).
func versionMarkVal(v int, since int) string {
	if v < since {
		return ""
	}
	return " · v" + strconv.Itoa(v)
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
	var before apiv3.DocumentResponse
	if _, err := g.getTyped(path, &before); err != nil {
		return Output{}, err
	}
	already := derefStr(before.ArchivedAt) != ""
	var r apiv3.DocumentResponse
	raw, err := g.sendTyped("POST", path+"/"+routeAction[action], nil, &r)
	if err != nil {
		return Output{}, err
	}
	title := OneLine(r.Title, 100)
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
	var before apiv3.DocumentResponse
	if _, err := g.getTyped(path, &before); err != nil {
		return Output{}, err
	}
	already := derefStr(before.PinnedAt) != ""
	var r apiv3.DocumentResponse
	raw, err := g.sendTyped("POST", path+"/"+routeAction[action], nil, &r)
	if err != nil {
		return Output{}, err
	}
	title := OneLine(r.Title, 100)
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
