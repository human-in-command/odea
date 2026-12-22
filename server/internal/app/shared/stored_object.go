package shared

import (
	"encoding/json"
	"strings"
)

// StoredObject is a JSON object read from a stored column whose writers vary by
// age. Each field is decoded on its own, so that a missing or mistyped value
// loses that field only, and keys keep their exact case.
type StoredObject map[string]json.RawMessage

// ReadStoredObject decodes raw, or returns nil when it is not a JSON object.
func ReadStoredObject(raw []byte) StoredObject {
	var o StoredObject
	if json.Unmarshal(raw, &o) != nil {
		return nil
	}
	return o
}

// StoredValue decodes raw as a T; false when it is absent, null or of another type.
func StoredValue[T any](raw json.RawMessage) (T, bool) {
	var v T
	if !StoredPresent(raw) || json.Unmarshal(raw, &v) != nil {
		var none T
		return none, false
	}
	return v, true
}

// StoredPresent reports whether a field holds a value other than null.
func StoredPresent(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

// String returns the first trimmed non-empty string found at any of keys.
func (o StoredObject) String(keys ...string) string {
	for _, k := range keys {
		if v, _ := StoredValue[string](o[k]); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// List returns the first of keys that holds an array.
func (o StoredObject) List(keys ...string) []json.RawMessage {
	for _, k := range keys {
		if v, ok := StoredValue[[]json.RawMessage](o[k]); ok {
			return v
		}
	}
	return nil
}
