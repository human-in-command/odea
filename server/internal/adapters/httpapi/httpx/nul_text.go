package httpx

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"

	"odea/server/internal/domain"
)

// The check of NUL characters at the entry: every JSON body is judged once, on the
// decoded value, so that a field the route does not read refuses nothing.

// connectorPrefix is left out of the check: the connector sends the state of every
// session of a machine in one batch, and gives up an action report on a 4xx.
const connectorPrefix = "/api/v3/connector/"

// SealedText is a text stored encrypted, as bytes: it may hold any character, so the
// check leaves it alone.
type SealedText string

var (
	rawMessageType = reflect.TypeOf(json.RawMessage(nil))
	sealedTextType = reflect.TypeOf(SealedText(""))
)

// checkNUL refuses the first text of the decoded body that holds a NUL character.
func checkNUL(r *http.Request, dst any) error {
	if strings.HasPrefix(r.URL.Path, connectorPrefix) {
		return nil
	}
	if field, found := findNUL(reflect.ValueOf(dst), ""); found {
		return domain.NULTextRefusal(field)
	}
	return nil
}

// findNUL walks a decoded value. field is built from the names of our own types,
// never from a received key.
func findNUL(v reflect.Value, field string) (string, bool) {
	switch v.Kind() {
	case reflect.String:
		return field, v.Type() != sealedTextType && domain.HoldsNUL(v.String())
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return "", false
		}
		return findNUL(v.Elem(), field)
	case reflect.Slice, reflect.Array:
		return findNULInList(v, field)
	case reflect.Map:
		return field, mapHoldsNUL(v, field)
	case reflect.Struct:
		return findNULInStruct(v, field)
	}
	return "", false
}

func findNULInList(v reflect.Value, field string) (string, bool) {
	if v.Type() == rawMessageType {
		return field, rawHoldsNUL(v.Bytes())
	}
	if v.Type().Elem().Kind() == reflect.Uint8 {
		return "", false // decoded binary content, not a text
	}
	for i := 0; i < v.Len(); i++ {
		if f, found := findNUL(v.Index(i), field); found {
			return f, true
		}
	}
	return "", false
}

// mapHoldsNUL reads keys and values, both named after the map itself: a key is received text.
func mapHoldsNUL(v reflect.Value, field string) bool {
	for _, key := range v.MapKeys() {
		if _, found := findNUL(key, field); found {
			return true
		}
		if _, found := findNUL(v.MapIndex(key), field); found {
			return true
		}
	}
	return false
}

func findNULInStruct(v reflect.Value, field string) (string, bool) {
	for i := 0; i < v.NumField(); i++ {
		if f, found := findNUL(v.Field(i), fieldName(field, v.Type().Field(i))); found {
			return f, true
		}
	}
	return "", false
}

// fieldName extends the path with the JSON name of a struct field. An embedded or
// unexported field adds nothing.
func fieldName(path string, f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		if f.Anonymous || !f.IsExported() {
			return path
		}
		name = f.Name
	}
	if path == "" {
		return name
	}
	return path + "." + name
}

// rawHoldsNUL reads a value kept undecoded, where a NUL is still written \u0000.
func rawHoldsNUL(raw []byte) bool {
	if !bytes.Contains(raw, []byte(`\u0000`)) {
		return false
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // a number too large for a float must not hide the text next to it
	if err := dec.Decode(&v); err != nil {
		return false // the route answers for a value it cannot read
	}
	_, found := findNUL(reflect.ValueOf(v), "")
	return found
}

// DecodeJSONKeys is DecodeJSON for a route that reads only some keys of an object:
// only those are checked for NUL characters.
func DecodeJSONKeys(w http.ResponseWriter, r *http.Request, dst *map[string]json.RawMessage, maxBytes int64, keys ...string) error {
	if err := decodeJSON(w, r, dst, maxBytes); err != nil {
		return err
	}
	if strings.HasPrefix(r.URL.Path, connectorPrefix) {
		return nil
	}
	for _, key := range keys {
		if rawHoldsNUL((*dst)[key]) {
			return domain.NULTextRefusal(key)
		}
	}
	return nil
}

// DecodeOptionalJSON reads a body a route can do without: what cannot be decoded is
// ignored, but a text holding a NUL character is still refused.
func DecodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	_ = decodeJSON(w, r, dst, maxBytes)
	return checkNUL(r, dst)
}
