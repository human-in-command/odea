// Unified document and file operations: `odea doc` and `odea file`.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func stringSliceArg(raw any) []string {
	switch xs := raw.(type) {
	case nil:
		return nil
	case []string:
		out := make([]string, len(xs))
		copy(out, xs)
		return out
	case []any:
		out := make([]string, 0, len(xs))
		for _, x := range xs {
			out = append(out, argString(x))
		}
		return out
	default:
		return nil
	}
}

func argString(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case json.Number:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func int64Arg(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case json.Number:
		raw := string(x)
		if strings.ContainsAny(raw, ".eE") {
			return 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func stringArgs(a A) []string { return stringSliceArg(a.Any("args")) }

func rawOrEmpty(r any) any {
	if r == nil {
		return json.RawMessage("{}")
	}
	return r
}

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
	default:
		return ""
	}
}

func (g *Operations) doc(a A, text *string) (Output, error) {
	target := a.String("target")
	rest := stringArgs(a)
	if isPositiveInt(target) {
		if len(rest) == 0 {
			return g.docList(target)
		}
		if len(rest) == 1 {
			return g.docRead(target, rest[0])
		}
		return Output{}, usage("too many arguments for reading a document", "odea doc <thread> [<n>[.<block>]]")
	}
	act := docActionName(target)
	if act == "" {
		return Output{}, usage("unknown doc action "+target, "odea doc <thread> [<n>[.<block>]] | odea doc new|add|edit|reply|ready|attach|detach|archive|restore|pin|unpin …")
	}
	if err := checkDocQuestionOptions(act, a); err != nil {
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
