package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// flexString decodes a JSON string and silently resets to "" on null or any
// non-string type so unrelated or mistyped fields never break struct decoding.
type flexString string

func (s *flexString) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || t[0] != '"' {
		*s = ""
		return nil
	}
	var out string
	if err := json.Unmarshal(t, &out); err != nil {
		*s = ""
		return nil
	}
	*s = flexString(out)
	return nil
}

// strictBool decodes a JSON boolean and silently resets to false on null or any
// non-boolean type.
type strictBool bool

func (b *strictBool) UnmarshalJSON(raw []byte) error {
	t := bytes.TrimSpace(raw)
	switch {
	case bytes.Equal(t, []byte("true")):
		*b = true
	default:
		*b = false
	}
	return nil
}

// flexBool decodes any JSON value according to truthiness without failing on
// non-boolean types.
type flexBool bool

func (b *flexBool) UnmarshalJSON(raw []byte) error {
	*b = flexBool(rawTruthy(raw))
	return nil
}

func rawTrimmed(raw json.RawMessage) json.RawMessage {
	return bytes.TrimSpace(raw)
}

func rawIsPresent(raw json.RawMessage) bool {
	t := rawTrimmed(raw)
	return len(t) > 0 && !bytes.Equal(t, []byte("null"))
}

func rawString(raw json.RawMessage) (string, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(t, &s); err != nil {
		return "", false
	}
	return s, true
}

func rawTruthy(raw json.RawMessage) bool {
	t := rawTrimmed(raw)
	switch {
	case len(t) == 0 || bytes.Equal(t, []byte("null")) || bytes.Equal(t, []byte("false")):
		return false
	case bytes.Equal(t, []byte("true")):
		return true
	case t[0] == '"':
		s, ok := rawString(t)
		return ok && s != ""
	case t[0] == '[':
		var list []json.RawMessage
		return json.Unmarshal(t, &list) != nil || len(list) > 0
	case t[0] == '{':
		var obj map[string]json.RawMessage
		return json.Unmarshal(t, &obj) != nil || len(obj) > 0
	default:
		f, err := strconv.ParseFloat(string(t), 64)
		return err != nil || f != 0
	}
}

func rawInt64(raw json.RawMessage) (int64, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 {
		return 0, false
	}
	if bytes.Equal(t, []byte("true")) {
		return 1, true
	}
	if bytes.Equal(t, []byte("false")) {
		return 0, true
	}
	if t[0] == '"' {
		s, ok := rawString(t)
		if !ok {
			return 0, false
		}
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return n, err == nil
	}
	if bytes.Equal(t, []byte("null")) || t[0] == '{' || t[0] == '[' {
		return 0, false
	}
	if n, err := strconv.ParseInt(string(t), 10, 64); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(string(t), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(f), true
	}
	return 0, false
}

// rawStrictInt matches pyjson.IntValue: accepts only integer JSON numbers
// (no booleans, strings, or floats).
func rawStrictInt(raw json.RawMessage) (int, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] == '"' || t[0] == '{' || t[0] == '[' ||
		bytes.Equal(t, []byte("true")) || bytes.Equal(t, []byte("false")) ||
		bytes.Equal(t, []byte("null")) || bytes.ContainsAny(t, ".eE") {
		return 0, false
	}
	n, err := strconv.Atoi(string(t))
	return n, err == nil
}

func rawInt(raw json.RawMessage) (int, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 {
		return 0, false
	}
	if bytes.Equal(t, []byte("true")) {
		return 1, true
	}
	if bytes.Equal(t, []byte("false")) {
		return 0, true
	}
	if t[0] == '"' {
		s, ok := rawString(t)
		if !ok {
			return 0, false
		}
		n, err := strconv.Atoi(strings.TrimSpace(s))
		return n, err == nil
	}
	if bytes.Equal(t, []byte("null")) || t[0] == '{' || t[0] == '[' {
		return 0, false
	}
	if n, err := strconv.Atoi(string(t)); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(string(t), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int(f), true
	}
	return 0, false
}

func rawStrictFloat64(raw json.RawMessage) (float64, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] == '"' || t[0] == '{' || t[0] == '[' ||
		bytes.Equal(t, []byte("true")) || bytes.Equal(t, []byte("false")) ||
		bytes.Equal(t, []byte("null")) {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(t), 64)
	return f, err == nil
}

func decodeAnyWithNumbers(raw json.RawMessage) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func rawFloat64(raw json.RawMessage) (float64, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return 0, false
	}
	if bytes.Equal(t, []byte("true")) {
		return 1, true
	}
	if bytes.Equal(t, []byte("false")) {
		return 0, true
	}
	if t[0] == '"' || t[0] == '{' || t[0] == '[' {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(t), 64)
	return f, err == nil
}

func rawStr(raw json.RawMessage) string {
	t := rawTrimmed(raw)
	switch {
	case len(t) == 0 || bytes.Equal(t, []byte("null")):
		return "None"
	case bytes.Equal(t, []byte("true")):
		return "True"
	case bytes.Equal(t, []byte("false")):
		return "False"
	case t[0] == '"':
		s, _ := rawString(t)
		return s
	default:
		return string(t)
	}
}

func rawEqualString(raw json.RawMessage, target string) bool {
	s, ok := rawString(raw)
	return ok && s == target
}

func rawEqualInt(raw json.RawMessage, target int) bool {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] == '"' || t[0] == '{' || t[0] == '[' ||
		bytes.Equal(t, []byte("null")) {
		return false
	}
	if bytes.Equal(t, []byte("true")) {
		return target == 1
	}
	if bytes.Equal(t, []byte("false")) {
		return target == 0
	}
	if n, err := strconv.ParseInt(string(t), 10, 64); err == nil {
		return n == int64(target)
	}
	if f, err := strconv.ParseFloat(string(t), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return f == float64(target)
	}
	return false
}

func unmarshalObject(raw json.RawMessage, dst any) bool {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] != '{' {
		return false
	}
	return json.Unmarshal(t, dst) == nil
}

func unmarshalArray(raw json.RawMessage) []json.RawMessage {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] != '[' {
		return nil
	}
	var out []json.RawMessage
	if json.Unmarshal(t, &out) != nil {
		return nil
	}
	return out
}

func compactJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// anyTruthy and anyStr handle boundary values coming from untouched packages
// (such as contract.Tool.Terminate or contract.Deliverer.Deliver).
func anyTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case []any:
		return len(x) > 0
	default:
		return true
	}
}

func anyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	case json.Number:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}
