package operations

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

var (
	rawMessageType = reflect.TypeOf(json.RawMessage(nil))
	timeType       = reflect.TypeOf(time.Time{})
	metricsIface   = reflect.TypeOf((*apiv3.SessionMetricsView)(nil)).Elem()
	metricsStruct  = reflect.TypeOf(apiv3.SessionMetricsMeasured{})
)

func rawBytesOf(raw any) []byte {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case json.RawMessage:
		return bytes.TrimSpace(v)
	case []byte:
		return bytes.TrimSpace(v)
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		return bytes.TrimSpace(data)
	}
}

// decodeRuntimeJSON decodes a server response into a canonical apiv3 struct.
// The fast path runs standard json.Unmarshal directly; when an older server
// returns a wrong-typed or null sibling field, it falls back to sanitizing the
// JSON against dst's reflected schema without duplicating response structs.
func decodeRuntimeJSON(raw json.RawMessage, dst any) error {
	if dst == nil {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if err := json.Unmarshal(trimmed, dst); err == nil {
		return nil
	}
	rv := reflect.ValueOf(dst)
	if !rv.IsValid() || rv.Kind() != reflect.Pointer || rv.IsNil() {
		return json.Unmarshal(trimmed, dst)
	}
	rv.Elem().SetZero()
	cleaned := sanitizeJSONForType(trimmed, rv.Type().Elem())
	if len(cleaned) == 0 || bytes.Equal(cleaned, []byte("null")) {
		return nil
	}
	return json.Unmarshal(cleaned, dst)
}

func sanitizeJSONForType(raw json.RawMessage, t reflect.Type) json.RawMessage {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return json.RawMessage("null")
	}
	if t == rawMessageType || t.Kind() == reflect.Interface {
		if t == metricsIface {
			return sanitizeStructJSON(b, metricsStruct)
		}
		return b
	}
	if t.Kind() == reflect.Pointer {
		return sanitizeJSONForType(b, t.Elem())
	}
	if t == timeType {
		return sanitizeTimeJSON(b)
	}
	switch t.Kind() {
	case reflect.String:
		return sanitizeStringJSON(b)
	case reflect.Bool:
		if bytes.Equal(b, []byte("true")) || bytes.Equal(b, []byte("false")) {
			return b
		}
		return json.RawMessage("null")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return sanitizeIntJSON(b)
	case reflect.Float32, reflect.Float64:
		return sanitizeFloatJSON(b)
	case reflect.Slice:
		return sanitizeSliceJSON(b, t.Elem())
	case reflect.Map:
		if t.Key().Kind() == reflect.String {
			return sanitizeMapJSON(b, t.Elem())
		}
		return json.RawMessage("null")
	case reflect.Struct:
		return sanitizeStructJSON(b, t)
	default:
		return json.RawMessage("null")
	}
}

func sanitizeTimeJSON(b []byte) json.RawMessage {
	if len(b) == 0 || b[0] != '"' {
		return json.RawMessage("null")
	}
	var ts time.Time
	if json.Unmarshal(b, &ts) != nil {
		return json.RawMessage("null")
	}
	return b
}

func sanitizeStringJSON(b []byte) json.RawMessage {
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return b
		}
		return json.RawMessage("null")
	}
	if b[0] == '-' || (b[0] >= '0' && b[0] <= '9') {
		quoted, err := json.Marshal(string(b))
		if err == nil {
			return quoted
		}
	}
	return json.RawMessage("null")
}

func sanitizeIntJSON(b []byte) json.RawMessage {
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		return json.RawMessage("null")
	}
	s := string(b)
	if strings.ContainsAny(s, ".eE") {
		return json.RawMessage("null")
	}
	if _, err := strconv.ParseInt(s, 10, 64); err != nil {
		return json.RawMessage("null")
	}
	return b
}

func sanitizeFloatJSON(b []byte) json.RawMessage {
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		return json.RawMessage("null")
	}
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return json.RawMessage("null")
	}
	return b
}

func expectsObject(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == rawMessageType || t == timeType {
		return false
	}
	return t.Kind() == reflect.Struct || t.Kind() == reflect.Map || t == metricsIface
}

func sanitizeSliceJSON(b []byte, elem reflect.Type) json.RawMessage {
	if b[0] != '[' {
		return json.RawMessage("null")
	}
	var items []json.RawMessage
	if json.Unmarshal(b, &items) != nil {
		return json.RawMessage("null")
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, item := range items {
		tr := bytes.TrimSpace(item)
		if len(tr) == 0 || bytes.Equal(tr, []byte("null")) {
			continue
		}
		if expectsObject(elem) && tr[0] != '{' {
			continue
		}
		cleaned := sanitizeJSONForType(tr, elem)
		if bytes.Equal(cleaned, []byte("null")) && elem.Kind() != reflect.Pointer && elem != rawMessageType {
			continue
		}
		out = append(out, cleaned)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("null")
	}
	return encoded
}

func sanitizeMapJSON(b []byte, elem reflect.Type) json.RawMessage {
	if b[0] != '{' {
		return json.RawMessage("null")
	}
	var src map[string]json.RawMessage
	if json.Unmarshal(b, &src) != nil {
		return json.RawMessage("null")
	}
	out := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		tr := bytes.TrimSpace(v)
		if len(tr) == 0 || bytes.Equal(tr, []byte("null")) {
			if elem.Kind() == reflect.Pointer || elem == rawMessageType {
				out[k] = json.RawMessage("null")
			}
			continue
		}
		if expectsObject(elem) && tr[0] != '{' {
			continue
		}
		cleaned := sanitizeJSONForType(tr, elem)
		if bytes.Equal(cleaned, []byte("null")) && elem.Kind() != reflect.Pointer && elem != rawMessageType {
			continue
		}
		out[k] = cleaned
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("null")
	}
	return encoded
}

func sanitizeStructJSON(b []byte, t reflect.Type) json.RawMessage {
	if b[0] != '{' {
		return json.RawMessage("null")
	}
	var src map[string]json.RawMessage
	if json.Unmarshal(b, &src) != nil {
		return json.RawMessage("null")
	}
	fields := structJSONFieldTypes(t)
	out := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		ft, ok := fields[k]
		if !ok {
			continue
		}
		cleaned := sanitizeJSONForType(v, ft)
		if bytes.Equal(cleaned, []byte("null")) && ft.Kind() != reflect.Pointer && ft.Kind() != reflect.Interface && ft != rawMessageType {
			continue
		}
		out[k] = cleaned
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return json.RawMessage("null")
	}
	return encoded
}

func structJSONFieldTypes(t reflect.Type) map[string]reflect.Type {
	out := make(map[string]reflect.Type, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag := sf.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			name = sf.Name
		}
		out[name] = sf.Type
	}
	return out
}

// -- tiny raw JSON helpers for legacy server fallbacks & wire key order --

func rawObjectField(raw json.RawMessage, keys ...string) (json.RawMessage, bool) {
	cur := bytes.TrimSpace(raw)
	for _, key := range keys {
		if len(cur) == 0 || cur[0] != '{' {
			return nil, false
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(cur, &m) != nil {
			return nil, false
		}
		val, ok := m[key]
		if !ok {
			return nil, false
		}
		cur = bytes.TrimSpace(val)
	}
	return cur, true
}

func rawObjectKeys(raw json.RawMessage) []string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			break
		}
		k, ok := kTok.(string)
		if !ok {
			break
		}
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			break
		}
		keys = append(keys, k)
	}
	return keys
}

func rawArrayElements(raw json.RawMessage) []json.RawMessage {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '[' {
		return nil
	}
	var elems []json.RawMessage
	if json.Unmarshal(b, &elems) != nil {
		return nil
	}
	return elems
}

func rawStringField(raw json.RawMessage, keys ...string) string {
	val, ok := rawObjectField(raw, keys...)
	if !ok {
		return ""
	}
	var s laxString
	if json.Unmarshal(val, &s) != nil {
		return ""
	}
	return s.String()
}

func rawIntField(raw json.RawMessage, keys ...string) (int64, bool) {
	val, ok := rawObjectField(raw, keys...)
	if !ok {
		return 0, false
	}
	var n strictInt
	if json.Unmarshal(val, &n) != nil {
		return 0, false
	}
	return n.Int64()
}

func rawFloatField(raw json.RawMessage, keys ...string) (float64, bool) {
	val, ok := rawObjectField(raw, keys...)
	if !ok {
		return 0, false
	}
	var f laxFloat
	if json.Unmarshal(val, &f) != nil {
		return 0, false
	}
	return f.Float64()
}

func rawBoolField(raw json.RawMessage, keys ...string) (bool, bool) {
	val, ok := rawObjectField(raw, keys...)
	if !ok {
		return false, false
	}
	if bytes.Equal(val, []byte("true")) {
		return true, true
	}
	if bytes.Equal(val, []byte("false")) {
		return false, true
	}
	return false, false
}
