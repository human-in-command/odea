package connector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func rawTrimmed(raw json.RawMessage) json.RawMessage {
	return bytes.TrimSpace(raw)
}

func rawIsNull(raw json.RawMessage) bool {
	t := rawTrimmed(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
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

func rawInt64(raw json.RawMessage) (int64, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || t[0] == '"' || bytes.Equal(t, []byte("true")) || bytes.Equal(t, []byte("false")) ||
		bytes.Equal(t, []byte("null")) || bytes.ContainsAny(t, ".eE") {
		return 0, false
	}
	n, err := strconv.ParseInt(string(t), 10, 64)
	return n, err == nil
}

func rawInt(raw json.RawMessage) (int, bool) {
	n, ok := rawInt64(raw)
	if !ok || n < math.MinInt || n > math.MaxInt {
		return 0, false
	}
	return int(n), true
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

func rawAny(raw json.RawMessage) any {
	t := rawTrimmed(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(t))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	return v
}

func formatCompatFloat(f float64) string {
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
		if !strings.ContainsRune(s, '.') {
			s += ".0"
		}
		return s
	}
	return e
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
		if s, ok := rawString(t); ok {
			return s
		}
		return string(t)
	case t[0] == '[' || t[0] == '{':
		return string(t)
	default:
		if !bytes.ContainsAny(t, ".eE") {
			return string(t)
		}
		if f, err := strconv.ParseFloat(string(t), 64); err == nil {
			return formatCompatFloat(f)
		}
		return string(t)
	}
}

func rawStrOrEmpty(raw json.RawMessage) string {
	if !rawTruthy(raw) {
		return ""
	}
	return rawStr(raw)
}

func anyStr(v any) string {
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
	case float64:
		return formatCompatFloat(x)
	default:
		return fmt.Sprint(v)
	}
}

func marshalRawFallback(raw []byte, rep any) []byte {
	if len(raw) > 0 {
		return raw
	}
	if rep == nil {
		return nil
	}
	b, err := json.Marshal(rep)
	if err != nil {
		return nil
	}
	return b
}

func textOrNonePtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptrBool(v bool) *bool { return &v }
