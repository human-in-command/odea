package connector

import (
	"bytes"
	"encoding/json"
)

// OrderedEntry holds a key-value pair in an OrderedMap.
type OrderedEntry[V any] struct {
	Key   string
	Value V
}

// OrderedMap preserves insertion order when marshaling JSON objects without
// HTML escaping, matching the wire byte layout expected by Odea.
type OrderedMap[V any] struct {
	entries []OrderedEntry[V]
	index   map[string]int
}

// NewOrderedMap returns an empty OrderedMap.
func NewOrderedMap[V any]() *OrderedMap[V] {
	return &OrderedMap[V]{index: map[string]int{}}
}

// Set inserts or updates key while preserving its first insertion position.
func (m *OrderedMap[V]) Set(key string, value V) {
	if m.index == nil {
		m.index = map[string]int{}
	}
	if idx, ok := m.index[key]; ok {
		m.entries[idx].Value = value
		return
	}
	m.index[key] = len(m.entries)
	m.entries = append(m.entries, OrderedEntry[V]{Key: key, Value: value})
}

// Get returns the value for key and whether it is present.
func (m *OrderedMap[V]) Get(key string) (V, bool) {
	var zero V
	if m == nil || m.index == nil {
		return zero, false
	}
	idx, ok := m.index[key]
	if !ok {
		return zero, false
	}
	return m.entries[idx].Value, true
}

// Has reports whether key exists in the map.
func (m *OrderedMap[V]) Has(key string) bool {
	if m == nil || m.index == nil {
		return false
	}
	_, ok := m.index[key]
	return ok
}

// Keys returns all keys in insertion order.
func (m *OrderedMap[V]) Keys() []string {
	if m == nil {
		return nil
	}
	out := make([]string, len(m.entries))
	for i, e := range m.entries {
		out[i] = e.Key
	}
	return out
}

// Len returns the number of entries.
func (m *OrderedMap[V]) Len() int {
	if m == nil {
		return 0
	}
	return len(m.entries)
}

// Entries returns a copy of the ordered entries.
func (m *OrderedMap[V]) Entries() []OrderedEntry[V] {
	if m == nil {
		return nil
	}
	return append([]OrderedEntry[V](nil), m.entries...)
}

func encodeNoEscapeHTML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

// MarshalJSON writes entries in insertion order without escaping <, >, or &.
func (m *OrderedMap[V]) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("null"), nil
	}
	if len(m.entries) == 0 {
		return []byte("{}"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, e := range m.entries {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := encodeNoEscapeHTML(e.Key)
		if err != nil {
			return nil, err
		}
		v, err := encodeNoEscapeHTML(e.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func orderedEqualJSON[V any](a, b *OrderedMap[V]) bool {
	if a == nil && b == nil {
		return true
	}
	ba, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ba, bb)
}
