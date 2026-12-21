package delivery

import (
	"bytes"
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"
)

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func rawObjectMap(raw any) (map[string]json.RawMessage, bool) {
	if raw == nil {
		return nil, false
	}
	var b []byte
	switch x := raw.(type) {
	case json.RawMessage:
		b = x
	case []byte:
		b = x
	case map[string]json.RawMessage:
		if x == nil {
			return nil, false
		}
		return x, true
	default:
		var err error
		b, err = encodeJSON(raw)
		if err != nil {
			return nil, false
		}
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return nil, false
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(b, &out); err != nil || out == nil {
		return nil, false
	}
	return out, true
}

func renameRawKeys(m map[string]json.RawMessage, names map[string]string) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		if _, legacy := names[k]; !legacy {
			out[k] = v
		}
	}
	for old, name := range names {
		if v, ok := m[old]; ok {
			if _, present := out[name]; !present {
				out[name] = v
			}
		}
	}
	return out
}

func isJSONNullOrEmpty(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) == 0 || bytes.Equal(b, []byte("null"))
}

func jsonInt(raw json.RawMessage) (int64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "true" || s == "false" || s[0] == '"' || s[0] == '{' || s[0] == '[' || strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

func jsonIntValue(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "true" || s == "false" || s[0] == '"' || s[0] == '{' || s[0] == '[' || strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func jsonFloat(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "true" || s == "false" || s[0] == '"' || s[0] == '{' || s[0] == '[' {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func jsonStringStrict(raw json.RawMessage) (string, bool) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || b[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return "", false
	}
	return s, true
}

func jsonBoolStrict(raw json.RawMessage) (bool, bool) {
	b := bytes.TrimSpace(raw)
	switch {
	case bytes.Equal(b, []byte("true")):
		return true, true
	case bytes.Equal(b, []byte("false")):
		return false, true
	default:
		return false, false
	}
}

func jsonTruthy(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte("false")) {
		return false
	}
	if bytes.Equal(b, []byte("true")) {
		return true
	}
	switch b[0] {
	case '"':
		var s string
		return json.Unmarshal(b, &s) == nil && s != ""
	case '[':
		var list []json.RawMessage
		return json.Unmarshal(b, &list) == nil && len(list) > 0
	case '{':
		var obj map[string]json.RawMessage
		return json.Unmarshal(b, &obj) == nil && len(obj) > 0
	default:
		f, err := strconv.ParseFloat(string(b), 64)
		return err != nil || f != 0
	}
}

func jsonPyFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	i := strings.IndexByte(e, 'e')
	exp, _ := strconv.Atoi(e[i+1:])
	if exp >= -4 && exp < 16 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.ContainsAny(s, ".") {
			s += ".0"
		}
		return s
	}
	return e
}

func jsonPyStr(raw json.RawMessage) string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return "None"
	}
	if bytes.Equal(b, []byte("true")) {
		return "True"
	}
	if bytes.Equal(b, []byte("false")) {
		return "False"
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return s
		}
	}
	s := string(b)
	if !strings.ContainsAny(s, ".eE") {
		var bi big.Int
		if _, ok := bi.SetString(s, 10); ok {
			return bi.String()
		}
		return s
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return jsonPyFloat(f)
	}
	return s
}

func jsonPyStrOr(raw json.RawMessage, fallback string) string {
	if !jsonTruthy(raw) {
		return fallback
	}
	return jsonPyStr(raw)
}
