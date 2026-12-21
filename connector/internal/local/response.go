package local

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Response is the connector's response: `{v, code, output, notes, ...}`.
// Raw JSON bytes are preserved alongside indexed fields so callers can read
// typed fields or decode into a typed struct without losing wire fidelity.
type Response struct {
	raw    json.RawMessage
	fields map[string]json.RawMessage
}

// NewResponse constructs a Response from a JSON-serializable value.
func NewResponse(v any) (*Response, error) {
	b, err := encode(v)
	if err != nil {
		return nil, err
	}
	var r Response
	if err := r.UnmarshalJSON(b); err != nil {
		return nil, err
	}
	return &r, nil
}

// Raw returns the raw JSON object bytes of the response.
func (r *Response) Raw() json.RawMessage {
	if r == nil {
		return nil
	}
	if len(r.raw) > 0 {
		return r.raw
	}
	if r.fields == nil {
		return nil
	}
	b, err := encode(r.fields)
	if err != nil {
		return nil
	}
	return b
}

// MarshalJSON implements json.Marshaler, preserving the original JSON object.
func (r *Response) MarshalJSON() ([]byte, error) {
	if r == nil {
		return []byte("null"), nil
	}
	raw := r.Raw()
	if len(raw) == 0 {
		return []byte("null"), nil
	}
	return raw, nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (r *Response) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		r.raw = nil
		r.fields = nil
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("expected JSON object")
	}
	r.raw = append(json.RawMessage(nil), trimmed...)
	r.fields = m
	return nil
}

// Field returns the raw JSON value for key, if present.
func (r *Response) Field(key string) (json.RawMessage, bool) {
	if r == nil || r.fields == nil {
		return nil, false
	}
	v, ok := r.fields[key]
	return v, ok
}

// Decode unmarshals the response JSON object into dst.
func (r *Response) Decode(dst any) error {
	raw := r.Raw()
	if len(raw) == 0 {
		return io.EOF
	}
	return json.Unmarshal(raw, dst)
}

// Output is the text to print.
func (r *Response) Output() string {
	return r.String("output")
}

// unmarshalJSONString decodes raw only when it is a JSON string literal
// (excluding JSON null, which json.Unmarshal would silently turn into "").
func unmarshalJSONString(raw json.RawMessage, dst *string) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '"' && json.Unmarshal(t, dst) == nil
}

// String returns a string field, or "" if missing or not a JSON string.
func (r *Response) String(key string) string {
	raw, ok := r.Field(key)
	if !ok {
		return ""
	}
	var s string
	if !unmarshalJSONString(raw, &s) {
		return ""
	}
	return s
}

// Strings returns a string-slice field, keeping only string elements.
func (r *Response) Strings(key string) []string {
	raw, ok := r.Field(key)
	if !ok {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		var s string
		if unmarshalJSONString(item, &s) {
			out = append(out, s)
		}
	}
	return out
}

// Int64 returns an integer field, or (0, false) if missing or not an integer.
func (r *Response) Int64(key string) (int64, bool) {
	raw, ok := r.Field(key)
	if !ok {
		return 0, false
	}
	return jsonInt64Value(raw)
}

// Notes returns the connector's notes (on error output).
func (r *Response) Notes() []string {
	raw, ok := r.Field("notes")
	if !ok {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		var s string
		if unmarshalJSONString(item, &s) {
			out = append(out, s)
			continue
		}
		if bytes.Equal(bytes.TrimSpace(item), []byte("null")) {
			continue
		}
		var v any
		dec := json.NewDecoder(bytes.NewReader(item))
		dec.UseNumber()
		if dec.Decode(&v) == nil {
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

// Code follows the Python's `main()`: an integer from 0 to 127, otherwise
// REFUSAL (1). A Python boolean is an integer (True → 1).
func (r *Response) Code(refusal int) int {
	raw, ok := r.Field("code")
	if !ok {
		return refusal
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return refusal
	}
	switch c := v.(type) {
	case bool:
		if c {
			return 1
		}
		return 0
	case json.Number:
		if !strings.ContainsAny(c.String(), ".eE") {
			if n, err := strconv.ParseInt(c.String(), 10, 64); err == nil && n >= 0 && n < 128 {
				return int(n)
			}
		}
	}
	return refusal
}
