package operations

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

func isPositiveInt(v string) bool {
	if v == "" {
		return false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return err == nil && n >= 0
}

func stringArgs(a A) []string { return argStringList(a, "args") }

func (g *Operations) getTyped(path string, dst any) (json.RawMessage, error) {
	return g.sendTyped("GET", path, nil, dst)
}

func (g *Operations) sendTyped(method, path string, body any, dst any) (json.RawMessage, error) {
	answer, err := g.raw(method, path, body)
	if err != nil {
		return nil, err
	}
	answer = bytes.TrimSpace(answer)
	if len(answer) == 0 || string(answer) == "null" {
		answer = json.RawMessage("{}")
	}
	answer = asShown(answer)
	if err := decodeContentValue(answer, dst); err != nil {
		return nil, err
	}
	return answer, nil
}

func parseDocTarget(raw string) (deckID, blockRef string, err error) {
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		deckID, blockRef = raw[:i], raw[i+1:]
		if !isPositiveInt(deckID) || !isPositiveInt(blockRef) {
			return "", "", usage("invalid document target "+raw, "expected <n> or <n>.<block> (positive integers)")
		}
		return deckID, blockRef, nil
	}
	if !isPositiveInt(raw) {
		return "", "", usage("invalid document number "+raw, "expected <n> or <n>.<block>")
	}
	return raw, "", nil
}

func docActionName(raw string) string {
	switch raw {
	case "new", "nouveau":
		return "new"
	case "add", "ajouter":
		return "add"
	case "edit", "modifier":
		return "edit"
	case "reply", "repondre":
		return "reply"
	case "ready", "pret":
		return "ready"
	case "attach", "rattacher":
		return "attach"
	case "detach", "detacher":
		return "detach"
	case "archive", "archiver":
		return "archive"
	case "restore", "restaurer":
		return "restore"
	case "pin", "epingler":
		return "pin"
	case "unpin", "desepingler":
		return "unpin"
	case "confirm":
		return "confirm"
	case "take":
		return "take"
	case "release":
		return "release"
	default:
		return ""
	}
}

func (g *Operations) doc(a A, text *string) (Output, error) {
	target := a.String("target")
	rest := stringArgs(a)
	if isPositiveInt(target) {
		if len(rest) == 0 {
			if a.Bool("changed") {
				return Output{}, usage("--changed needs a document: what changed in it since you last read it", "odea doc <thread> <n> --changed")
			}
			return g.docList(target)
		}
		if len(rest) == 1 {
			if a.Bool("changed") {
				return g.docReadChanged(target, rest[0])
			}
			return g.docRead(target, rest[0])
		}
		return Output{}, usage("too many arguments for reading a document", "odea doc <thread> [<n>[.<block>]]")
	}
	act := docActionName(target)
	if act == "" {
		return Output{}, usage("unknown doc action "+target, "odea doc <thread> [<n>[.<block>]] | odea doc new|add|edit|reply|ready|attach|detach|archive|restore|pin|unpin|confirm|take|release …")
	}
	if a.Bool("changed") {
		return Output{}, usage("--changed goes with reading a document, not with doc "+act, "odea doc <thread> <n> --changed")
	}
	if err := checkDocQuestionOptions(act, a); err != nil {
		return Output{}, err
	}
	if err := checkDocPanelOptions(act, a); err != nil {
		return Output{}, err
	}
	switch act {
	case "new":
		return g.docNew(a, rest, text)
	case "add":
		return g.docAdd(a, rest, text)
	case "edit":
		return g.docEdit(a, rest, text)
	case "reply":
		return g.docReply(a, rest, text)
	case "ready":
		return g.docReady(a, rest)
	case "attach":
		return g.docAttach(a, rest)
	case "detach":
		return g.docDetach(a, rest)
	case "take":
		return g.docClaim(a, rest, "take")
	case "release":
		return g.docClaim(a, rest, "release")
	default:
		return g.docStateAction(act, rest)
	}
}

func docStateLabel(d *apiv3.DeckResponse) string {
	if d == nil {
		return "ready"
	}
	if st := string(d.State); st != "" {
		return st
	}
	return "ready"
}

func docNatureLabel(d *apiv3.DeckResponse) string {
	if d != nil && d.Nature == apiv3.DeckNatureRead {
		return "to read"
	}
	return "to decide"
}

func docRoundLabel(d *apiv3.DeckResponse) string {
	var r int
	if d != nil && d.Round >= 1 {
		r = d.Round
	}
	if r < 1 {
		r = 1
	}
	return "round " + strconv.Itoa(r)
}
