// Unified document and file operations: `odea doc` and `odea file`.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/pyjson"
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

func decodeJSONValue(r any, dst any) error {
	if r == nil {
		return nil
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return &OperationError{"AttributeError"}
	}
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte("false")) ||
		bytes.Equal(b, []byte("0")) || bytes.Equal(b, []byte(`""`)) || bytes.Equal(b, []byte("[]")) {
		return nil
	}
	if b[0] != '{' {
		return &OperationError{"AttributeError"}
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(b, dst)
}

// toPyJSON converts a typed request struct to *pyjson.Object at the boundary
// with Operations.call / v3fake until the remaining operations packages are typed.
func toPyJSON(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return pyjson.Load(raw)
}

func toPyJSONObject(v any) *pyjson.Object {
	loaded, err := toPyJSON(v)
	if err != nil {
		return nil
	}
	return pyjson.Obj(loaded)
}

func (g *Operations) getTyped(path string, dst any) (any, error) {
	r, err := g.call("GET", path, nil)
	if err != nil {
		return nil, err
	}
	if err := decodeJSONValue(r, dst); err != nil {
		return nil, err
	}
	return rawOrEmpty(r), nil
}

func (g *Operations) sendTyped(method, path string, body any, dst any) (any, error) {
	wireBody, err := toPyJSON(body)
	if err != nil {
		return nil, err
	}
	r, err := g.call(method, path, wireBody)
	if err != nil {
		return nil, err
	}
	if err := decodeJSONValue(r, dst); err != nil {
		return nil, err
	}
	return rawOrEmpty(r), nil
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

func docStateLabel(d *deckPayload) string {
	if d == nil {
		return "ready"
	}
	if st := d.State.String(); st != "" {
		return st
	}
	return "ready"
}

func docNatureLabel(d *deckPayload) string {
	if d != nil && d.Nature.String() == "read" {
		return "to read"
	}
	return "to decide"
}

func docRoundLabel(d *deckPayload) string {
	var r int64
	if d != nil {
		if v, ok := d.Round.Int64(); ok && v >= 1 {
			r = v
		}
	}
	if r < 1 {
		r = 1
	}
	return "round " + strconv.FormatInt(r, 10)
}
