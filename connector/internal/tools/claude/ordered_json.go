package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type orderedField struct {
	Key string
	Val any
}

// orderedObj preserves JSON object key order and exact json.Number text for
// round-tripping Claude Code configuration files (~/.claude.json, settings.json).
type orderedObj struct {
	fields []orderedField
	index  map[string]int
}

func newOrderedObj() *orderedObj {
	return &orderedObj{index: map[string]int{}}
}

func (o *orderedObj) Len() int {
	if o == nil {
		return 0
	}
	return len(o.fields)
}

func (o *orderedObj) Keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.fields))
	for i, f := range o.fields {
		out[i] = f.Key
	}
	return out
}

func (o *orderedObj) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.index[key]
	return ok
}

func (o *orderedObj) Get(key string) any {
	if o == nil {
		return nil
	}
	i, ok := o.index[key]
	if !ok {
		return nil
	}
	return o.fields[i].Val
}

func (o *orderedObj) Set(key string, val any) {
	if o.index == nil {
		o.index = map[string]int{}
	}
	if i, ok := o.index[key]; ok {
		o.fields[i].Val = val
		return
	}
	o.index[key] = len(o.fields)
	o.fields = append(o.fields, orderedField{Key: key, Val: val})
}

func (o *orderedObj) Del(key string) {
	if o == nil {
		return
	}
	i, ok := o.index[key]
	if !ok {
		return
	}
	delete(o.index, key)
	o.fields = append(o.fields[:i], o.fields[i+1:]...)
	for j := i; j < len(o.fields); j++ {
		o.index[o.fields[j].Key] = j
	}
}

func parseOrderedJSON(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	val, err := decodeOrderedValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON tokens")
	}
	return val, nil
}

func decodeOrderedValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		return decodeOrderedObject(dec)
	case '[':
		return decodeOrderedArray(dec)
	default:
		return nil, fmt.Errorf("unexpected delimiter %q", d)
	}
}

func decodeOrderedObject(dec *json.Decoder) (*orderedObj, error) {
	obj := newOrderedObj()
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, errors.New("expected string key")
		}
		val, err := decodeOrderedValue(dec)
		if err != nil {
			return nil, err
		}
		obj.Set(key, val)
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return nil, errors.New("expected closing brace")
	}
	return obj, nil
}

func decodeOrderedArray(dec *json.Decoder) ([]any, error) {
	var arr []any
	for dec.More() {
		val, err := decodeOrderedValue(dec)
		if err != nil {
			return nil, err
		}
		arr = append(arr, val)
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim(']') {
		return nil, errors.New("expected closing bracket")
	}
	if arr == nil {
		arr = []any{}
	}
	return arr, nil
}

func sameOrderedContents(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case json.Number:
		y, ok := b.(json.Number)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameOrderedContents(x[i], y[i]) {
				return false
			}
		}
		return true
	case *orderedObj:
		y, ok := b.(*orderedObj)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for i, f := range x.fields {
			if f.Key != y.fields[i].Key || !sameOrderedContents(f.Val, y.fields[i].Val) {
				return false
			}
		}
		return true
	}
	return false
}

// ClaudeJSON formats a value parsed by parseOrderedJSON as JSON.stringify(v, null, 2).
func ClaudeJSON(v any) string {
	var b strings.Builder
	jsJSON(&b, v, 0)
	return b.String()
}

func jsJSON(b *strings.Builder, v any, level int) {
	nl := func(n int) {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat("  ", n))
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case json.Number:
		b.WriteString(string(x))
	case string:
		jsString(b, x)
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(level + 1)
			jsJSON(b, e, level+1)
		}
		nl(level)
		b.WriteByte(']')
	case *orderedObj:
		if x.Len() == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, f := range x.fields {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(level + 1)
			jsString(b, f.Key)
			b.WriteString(": ")
			jsJSON(b, f.Val, level+1)
		}
		nl(level)
		b.WriteByte('}')
	default:
		if s, err := compactJSON(x); err == nil {
			b.WriteString(s)
		}
	}
}

func jsString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
