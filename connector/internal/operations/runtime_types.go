package operations

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// decodeRawJSON decodes an arbitrary response value (such as *pyjson.Object,
// map[string]any, json.RawMessage, or struct) into dst.
func decodeRawJSON(raw any, dst any) error {
	return decodeRuntimeJSON(raw, dst)
}

func isJSONObjectRaw(raw any) bool {
	if raw == nil {
		return false
	}
	var data []byte
	switch v := raw.(type) {
	case json.RawMessage:
		data = v
	case []byte:
		data = v
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return false
		}
	}
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

func orElseRaw(raw any) any {
	if raw == nil {
		return json.RawMessage("{}")
	}
	if b, ok := raw.(bool); ok && !b {
		return json.RawMessage("{}")
	}
	return raw
}

func (g *Operations) getRuntime(path string, dst any) (any, error) {
	r, err := g.call("GET", path, nil)
	if err != nil {
		return nil, err
	}
	if isFalsyJSONRaw(r) {
		if dst != nil {
			_ = decodeRawJSON(json.RawMessage("{}"), dst)
		}
		return json.RawMessage("{}"), nil
	}
	if r != nil && !isJSONObjectRaw(r) {
		return nil, &OperationError{"AttributeError"}
	}
	if dst != nil {
		_ = decodeRawJSON(r, dst)
	}
	return orElseRaw(r), nil
}

func isFalsyJSONRaw(raw any) bool {
	if raw == nil {
		return true
	}
	var data []byte
	switch v := raw.(type) {
	case json.RawMessage:
		data = v
	case []byte:
		data = v
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return true
		}
	}
	return isFalsyJSON(bytes.TrimSpace(data))
}

// laxFloat decodes a strict JSON number (int or float, never bool or string).
type laxFloat struct {
	val float64
	ok  bool
}

func (f *laxFloat) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		f.val, f.ok = 0, false
		return nil
	}
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		f.val, f.ok = 0, false
		return nil
	}
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		f.val, f.ok = 0, false
		return nil
	}
	f.val, f.ok = v, true
	return nil
}

func (f laxFloat) Float64() (float64, bool) { return f.val, f.ok }

func formatPyFloat(f float64) string {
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

func formatThousands(n int64) string {
	raw := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign, raw = "-", raw[1:]
	}
	var b strings.Builder
	for i, c := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return sign + b.String()
}

func trimPySpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x1f',
			'\u0085', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000':
			return true
		}
		return r >= '\u2000' && r <= '\u200a'
	})
}

func intArg(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		if x == float64(int64(x)) {
			return int(x), true
		}
	case json.Number:
		if !strings.ContainsAny(string(x), ".eE") {
			if n, err := strconv.Atoi(string(x)); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

// orderedKV holds a key-value pair decoded from a JSON object in wire order.
type orderedKV[T any] struct {
	Key string
	Val T
}

// orderedMap decodes a JSON object preserving key order and skipping malformed values.
type orderedMap[T any] struct {
	entries []orderedKV[T]
	byKey   map[string]T
}

func (m *orderedMap[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '{' {
		m.entries = nil
		m.byKey = nil
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil
	}
	m.entries = nil
	m.byKey = make(map[string]T)
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			break
		}
		k, ok := kTok.(string)
		if !ok {
			break
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			break
		}
		var val T
		if json.Unmarshal(raw, &val) != nil {
			continue
		}
		if _, exists := m.byKey[k]; !exists {
			m.entries = append(m.entries, orderedKV[T]{Key: k, Val: val})
		} else {
			for idx := range m.entries {
				if m.entries[idx].Key == k {
					m.entries[idx].Val = val
					break
				}
			}
		}
		m.byKey[k] = val
	}
	return nil
}

// -- machines, spawn, terminate, handoff --

type launchRequestBody struct {
	Machine          any             `json:"machine"`
	Tool             any             `json:"tool,omitempty"`
	Role             any             `json:"role"`
	Level            any             `json:"level,omitempty"`
	Repository       any             `json:"repository,omitempty"`
	Folder           any             `json:"folder,omitempty"`
	Model            *string         `json:"model,omitempty"`
	Reasoning        any             `json:"reasoning,omitempty"`
	Isolation        any             `json:"isolation,omitempty"`
	Confirm          bool            `json:"confirm,omitempty"`
	ConfirmExhausted bool            `json:"confirm_exhausted,omitempty"`
	ConfirmRunning   bool            `json:"confirm_running,omitempty"`
	ApprovedBy       any             `json:"approved_by,omitempty"`
	Because          any             `json:"because,omitempty"`
	DocIDs           []int64         `json:"doc_ids,omitempty"`
	DocReadonly      bool            `json:"doc_readonly,omitempty"`
	Brief            string          `json:"brief,omitempty"`
	OutputSchema     json.RawMessage `json:"output_schema,omitempty"`
	NewThread        *newThreadBody  `json:"new_thread,omitempty"`
	ThreadID         any             `json:"thread_id,omitempty"`
}

type newThreadBody struct {
	Subject any `json:"subject"`
	Goal    any `json:"goal,omitempty"`
}

type handoffRequestBody struct {
	Reason           any     `json:"reason,omitempty"`
	Tool             any     `json:"tool,omitempty"`
	Model            *string `json:"model,omitempty"`
	Reasoning        any     `json:"reasoning,omitempty"`
	Level            any     `json:"level,omitempty"`
	Confirm          bool    `json:"confirm,omitempty"`
	ConfirmExhausted bool    `json:"confirm_exhausted,omitempty"`
	ConfirmRunning   bool    `json:"confirm_running,omitempty"`
	ApprovedBy       any     `json:"approved_by,omitempty"`
}
