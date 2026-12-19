package httpapi

import (
	"encoding/json"
	"strings"
	"time"
)

// optionalNull is a JSON field that is absent in its zero value, null when set
// with nil, or the marshaled value of T. Used with `,omitzero`.
type optionalNull[T any] struct {
	set   bool
	value *T
}

func optValue[T any](v T) optionalNull[T] { return optionalNull[T]{set: true, value: &v} }

func optNull[T any]() optionalNull[T] { return optionalNull[T]{set: true} }

func optPtr[T any](p *T) optionalNull[T] {
	if p == nil {
		return optNull[T]()
	}
	v := *p
	return optValue(v)
}

// IsZero reports whether the field should be omitted under `,omitzero`.
func (o optionalNull[T]) IsZero() bool { return !o.set }

// MarshalJSON writes null when set without a value, or the JSON encoding of T.
func (o optionalNull[T]) MarshalJSON() ([]byte, error) {
	if o.value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*o.value)
}

// WebContractType declares the TypeScript shape MarshalJSON writes, for
// odea-webcontract: "%s | null" is instantiated with the type argument.
func (optionalNull[T]) WebContractType() string { return "%s | null" }

// decodeJSONStringPtr decodes a JSON string into *string, returning nil for
// empty, null, or non-string values.
func decodeJSONStringPtr(raw json.RawMessage) *string {
	if len(raw) == 0 {
		return nil
	}
	var s *string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	return s
}

// decodeOptionsSlice decodes stored request options (strings or {label} objects)
// into []string, returning nil for empty, null, or invalid JSON.
func decodeOptionsSlice(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, s)
			continue
		}
		var obj struct {
			Label *string `json:"label"`
		}
		if json.Unmarshal(it, &obj) == nil && obj.Label != nil {
			out = append(out, strings.TrimSpace(*obj.Label))
		}
	}
	return out
}

// decodeStringSlice decodes a JSON array of strings per element, returning a
// non-nil empty slice when raw is empty, null, or invalid.
func decodeStringSlice(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return []string{}
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// derefStrPtr is shared by the UI handlers of several files (quotas, pulse,
// machines, content…): it lives here, in one small named file, not in whichever
// handler file happened to be split first.
func derefStrPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ptrOf returns a pointer to v; it fills the nullable pointer fields of the
// typed UI payloads without a nil-check at each site.
func ptrOf[T any](v T) *T { return &v }

// nullableStrPtr is the typed twin of nullableString: "" becomes a nil *string,
// which encodes to null on a key that is always present.
func nullableStrPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nullableTimeStr is the typed twin of nullableTime: nil stays nil, otherwise
// the RFC3339Nano text, so dates on the wire keep their exact text form.
// nullableTimeStr is the typed twin of nullableTime: nil stays nil, otherwise
// the RFC3339Nano text, so dates on the wire keep their exact text form.
func nullableTimeStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

// canonicalRawJSON decodes raw JSON into any and re-encodes it, preserving
// alphabetical map key order, compact whitespace, and float64 formatting;
// invalid, empty, or JSON-null input returns nil so omitempty fields stay
// absent instead of rendering "null".
func canonicalRawJSON(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return json.RawMessage(b)
}
