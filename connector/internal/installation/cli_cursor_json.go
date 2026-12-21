package installation

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

type orderedEntry struct {
	Key   string
	Value json.RawMessage
}

// orderedObject preserves JSON object key order and raw value bytes (including
// large integers and nested formatting) across read-modify-write passes.
type orderedObject struct {
	entries []orderedEntry
	index   map[string]int
}

func newOrderedObject() *orderedObject {
	return &orderedObject{index: map[string]int{}}
}

func (o *orderedObject) Len() int {
	if o == nil {
		return 0
	}
	return len(o.entries)
}

func (o *orderedObject) Has(key string) bool {
	if o == nil || o.index == nil {
		return false
	}
	_, ok := o.index[key]
	return ok
}

func (o *orderedObject) Get(key string) json.RawMessage {
	if o == nil || o.index == nil {
		return nil
	}
	idx, ok := o.index[key]
	if !ok {
		return nil
	}
	return o.entries[idx].Value
}

func (o *orderedObject) Set(key string, val json.RawMessage) {
	if o.index == nil {
		o.index = map[string]int{}
	}
	cp := append(json.RawMessage(nil), val...)
	if idx, ok := o.index[key]; ok {
		o.entries[idx].Value = cp
		return
	}
	o.index[key] = len(o.entries)
	o.entries = append(o.entries, orderedEntry{Key: key, Value: cp})
}

func (o *orderedObject) Keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.entries))
	for i, e := range o.entries {
		out[i] = e.Key
	}
	return out
}

func (o *orderedObject) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return errors.New("expected JSON object")
	}
	o.entries = nil
	o.index = map[string]int{}
	for dec.More() {
		ktok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := ktok.(string)
		if !ok {
			return errors.New("expected string key")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return err
		}
		o.Set(key, val)
	}
	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := endTok.(json.Delim); !ok || d != '}' {
		return errors.New("expected closing brace")
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected trailing JSON token")
	}
	return nil
}

func (o *orderedObject) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	if len(o.entries) == 0 {
		return []byte("{}"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, e := range o.entries {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := encodeNoEscapeJSON(e.Key)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		val := bytes.TrimSpace(e.Value)
		if len(val) == 0 {
			val = []byte("null")
		}
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func encodeNoEscapeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func encodeIndentedNoEscapeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
