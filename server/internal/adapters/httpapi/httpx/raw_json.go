package httpx

import (
	"bytes"
	"encoding/json"
)

// UnescapedJSON encodes a value as WriteJSON would, HTML left as it is, so a
// raw value placed in a response reads as the decoded value it replaces.
func UnescapedJSON(v any) json.RawMessage {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return json.RawMessage("null")
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

// CanonicalRawMap returns a decoded JSON object whose values read on the wire as
// the decoded values they replace: keys sorted, numbers as floats, HTML
// unescaped. A nil map stays nil (null).
func CanonicalRawMap(m map[string]json.RawMessage) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, raw := range m {
		var decoded any
		if json.Unmarshal(raw, &decoded) != nil {
			return nil
		}
		out[k] = UnescapedJSON(decoded)
	}
	return out
}

func RawJSONValue(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil
	}
	return json.RawMessage(raw)
}
