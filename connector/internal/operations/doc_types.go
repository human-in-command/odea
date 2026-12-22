package operations

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// strictInt decodes a strict JSON integer (no floats, booleans, or quoted
// strings) without failing the enclosing struct on null or mismatched types.
type strictInt struct {
	val int64
	ok  bool
}

func (n *strictInt) UnmarshalJSON(data []byte) error {
	v, ok := parseStrictInt(bytes.TrimSpace(data))
	n.val, n.ok = v, ok
	return nil
}

func (n strictInt) Int64() (int64, bool) { return n.val, n.ok }

func (n strictInt) Int() (int, bool) {
	if !n.ok {
		return 0, false
	}
	return int(n.val), true
}

func (n strictInt) String() string {
	if !n.ok {
		return ""
	}
	return strconv.FormatInt(n.val, 10)
}

// laxString decodes JSON strings and numbers into a string, ignoring null or
// unexpected types so a malformed sibling field never fails a read.
type laxString string

func (l *laxString) UnmarshalJSON(data []byte) error {
	if s, ok := unmarshalLaxString(bytes.TrimSpace(data)); ok {
		*l = laxString(s)
		return nil
	}
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*l = ""
	}
	return nil
}

func (l laxString) String() string { return string(l) }

// laxBool decodes a JSON boolean without failing on null or unexpected types.
type laxBool bool

func (b *laxBool) UnmarshalJSON(data []byte) error {
	*b = laxBool(bytes.Equal(bytes.TrimSpace(data), []byte("true")))
	return nil
}

// laxSlice decodes a JSON array element-by-element, skipping null or malformed
// entries so one bad sibling never fails the whole list.
type laxSlice[T any] []T

func (s *laxSlice[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '[' {
		*s = nil
		return nil
	}
	var rawItems []json.RawMessage
	if json.Unmarshal(b, &rawItems) != nil {
		*s = nil
		return nil
	}
	out := make([]T, 0, len(rawItems))
	for _, rawItem := range rawItems {
		trimmed := bytes.TrimSpace(rawItem)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		var item T
		if json.Unmarshal(trimmed, &item) != nil {
			continue
		}
		if opt, ok := any(&item).(interface{ present() bool }); ok && !opt.present() {
			continue
		}
		out = append(out, item)
	}
	*s = out
	return nil
}

func parseStrictInt(b []byte) (int64, bool) {
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return 0, false
	}
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		return 0, false
	}
	raw := string(b)
	if strings.ContainsAny(raw, ".eE") {
		return 0, false
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func unmarshalLaxString(b []byte) (string, bool) {
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return "", false
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return s, true
		}
		return "", false
	}
	if b[0] == '-' || (b[0] >= '0' && b[0] <= '9') {
		return string(b), true
	}
	return "", false
}

var (
	rawMsgType       = reflect.TypeFor[json.RawMessage]()
	optionalTextType = reflect.TypeFor[apiv3.OptionalNull[string]]()
)

func decodeContentValue(r json.RawMessage, dst any) error {
	if r == nil {
		return nil
	}
	b := rawBytesOf(r)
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
	if !hasNullArrayElement(b) && json.Unmarshal(b, dst) == nil {
		return nil
	}
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return nil
	}
	decodeContentField(b, rv.Elem())
	return nil
}

func decodeContentField(trimmed []byte, rv reflect.Value) {
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if rv.Type() == optionalTextType {
			rv.Set(reflect.ValueOf(apiv3.OptNull[string]()))
		}
		return
	}
	switch rv.Type() {
	case rawMsgType:
		cp := make([]byte, len(trimmed))
		copy(cp, trimmed)
		rv.SetBytes(cp)
		return
	case optionalTextType:
		if s, ok := unmarshalLaxString(trimmed); ok {
			rv.Set(reflect.ValueOf(apiv3.OptValue(s)))
		}
		return
	}
	switch rv.Kind() {
	case reflect.Pointer:
		decodeContentPointer(trimmed, rv)
	case reflect.Struct:
		decodeContentStruct(trimmed, rv)
	case reflect.Slice:
		decodeContentSlice(trimmed, rv)
	case reflect.Int, reflect.Int64:
		if v, ok := parseStrictInt(trimmed); ok {
			rv.SetInt(v)
		}
	case reflect.Bool:
		rv.SetBool(bytes.Equal(trimmed, []byte("true")))
	case reflect.String:
		if s, ok := unmarshalLaxString(trimmed); ok {
			rv.SetString(s)
		}
	}
}

func decodeContentPointer(trimmed []byte, rv reflect.Value) {
	elemType := rv.Type().Elem()
	switch elemType.Kind() {
	case reflect.Struct:
		if elemType != optionalTextType && trimmed[0] != '{' {
			return
		}
	case reflect.Int, reflect.Int64:
		if _, ok := parseStrictInt(trimmed); !ok {
			return
		}
	case reflect.Bool:
		if !bytes.Equal(trimmed, []byte("true")) && !bytes.Equal(trimmed, []byte("false")) {
			return
		}
	case reflect.String:
		if _, ok := unmarshalLaxString(trimmed); !ok {
			return
		}
	}
	elem := reflect.New(elemType)
	decodeContentField(trimmed, elem.Elem())
	rv.Set(elem)
}

func decodeContentStruct(trimmed []byte, rv reflect.Value) {
	if trimmed[0] != '{' {
		return
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(trimmed, &obj) != nil {
		return
	}
	decodeContentStructMap(obj, rv)
}

func decodeContentStructMap(obj map[string]json.RawMessage, rv reflect.Value) {
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		sf := rt.Field(i)
		name := strings.Split(sf.Tag.Get("json"), ",")[0]
		if sf.Anonymous && name == "" && sf.Type.Kind() == reflect.Struct {
			decodeContentStructMap(obj, rv.Field(i))
			continue
		}
		if name != "" && name != "-" {
			if rawField, ok := obj[name]; ok {
				decodeContentField(bytes.TrimSpace(rawField), rv.Field(i))
			}
		}
	}
}

func decodeContentSlice(trimmed []byte, rv reflect.Value) {
	if trimmed[0] != '[' {
		return
	}
	var elems []json.RawMessage
	if json.Unmarshal(trimmed, &elems) != nil {
		return
	}
	elemType := rv.Type().Elem()
	isStruct := elemType.Kind() == reflect.Struct
	isInt := elemType.Kind() == reflect.Int || elemType.Kind() == reflect.Int64
	slice := reflect.MakeSlice(rv.Type(), 0, len(elems))
	for _, el := range elems {
		elTrim := bytes.TrimSpace(el)
		if len(elTrim) == 0 || bytes.Equal(elTrim, []byte("null")) {
			continue
		}
		if isStruct && elTrim[0] != '{' {
			continue
		}
		if isInt {
			if _, ok := parseStrictInt(elTrim); !ok {
				continue
			}
		}
		elemVal := reflect.New(elemType).Elem()
		decodeContentField(elTrim, elemVal)
		slice = reflect.Append(slice, elemVal)
	}
	rv.Set(slice)
}

func decodeFieldFromRaw[T any](raw json.RawMessage, key string) T {
	var zero T
	b := rawBytesOf(raw)
	if len(b) == 0 || b[0] != '{' {
		return zero
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(b, &obj) != nil {
		return zero
	}
	rawField, ok := obj[key]
	if !ok {
		return zero
	}
	valTrim := bytes.TrimSpace(rawField)
	if len(valTrim) == 0 || bytes.Equal(valTrim, []byte("null")) {
		return zero
	}
	var dst T
	rv := reflect.ValueOf(&dst).Elem()
	decodeContentField(valTrim, rv)
	return dst
}

func actorPresent(a apiv3.ActorIdentity) bool {
	return a.Name != "" || derefStr(a.Handle) != "" || derefStr(a.SessionCode) != "" || a.SessionRole != ""
}

func formatWho(w apiv3.ActorIdentity) string {
	if !actorPresent(w) {
		return "Odea"
	}
	h := derefStr(w.Handle)
	if h == "" {
		h = w.Name
	}
	if h == "" {
		h = "?"
	}
	if code := derefStr(w.SessionCode); code != "" {
		h += "#" + code
	}
	if w.SessionRole != "" {
		return h + " \"" + w.SessionRole + "\""
	}
	return h
}

func hasRawValue(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) > 0 && !bytes.Equal(b, []byte("null"))
}

type docChoice struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Resume bool   `json:"resume"`
}

func marshalChoicesWire(choices []docChoice) string {
	encodeStr := func(v string) string {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		return strings.TrimSuffix(buf.String(), "\n")
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, c := range choices {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`{"key": `)
		b.WriteString(encodeStr(c.Key))
		b.WriteString(`, "label": `)
		b.WriteString(encodeStr(c.Label))
		b.WriteString(`, "resume": `)
		b.WriteString(strconv.FormatBool(c.Resume))
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String()
}

type remarkAnchor struct {
	Quote string `json:"quote"`
}

// legacyRemarkExtras captures fields emitted only by older servers on remark
// creation responses (scalar woken string or reminder object).
type legacyRemarkExtras struct {
	woken    string
	reminder string
	already  bool
}

func decodeLegacyRemarkExtras(raw json.RawMessage) legacyRemarkExtras {
	var out legacyRemarkExtras
	out.woken = decodeFieldFromRaw[string](raw, "woken")
	out.already = decodeFieldFromRaw[bool](raw, "already")
	type reminderObj struct {
		Text string `json:"text"`
	}
	if rem := decodeFieldFromRaw[*reminderObj](raw, "reminder"); rem != nil {
		out.reminder = rem.Text
	}
	return out
}

type versionRequest struct {
	Version int64 `json:"version"`
}
