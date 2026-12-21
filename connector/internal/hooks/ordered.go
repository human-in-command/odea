package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type nodeKind uint8

const (
	nodeRaw nodeKind = iota
	nodeArray
	nodeObject
)

type jsonField struct {
	Key   string
	Value *jsonNode
}

type orderedObj struct {
	fields []jsonField
}

type jsonNode struct {
	kind nodeKind
	raw  json.RawMessage
	arr  []*jsonNode
	obj  *orderedObj
}

func newOrderedObj() *orderedObj { return &orderedObj{} }

func (o *orderedObj) keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.fields))
	for i, f := range o.fields {
		out[i] = f.Key
	}
	return out
}

func (o *orderedObj) has(k string) bool {
	if o == nil {
		return false
	}
	for _, f := range o.fields {
		if f.Key == k {
			return true
		}
	}
	return false
}

func (o *orderedObj) get(k string) (*jsonNode, bool) {
	if o == nil {
		return nil, false
	}
	for _, f := range o.fields {
		if f.Key == k {
			return f.Value, true
		}
	}
	return nil, false
}

func (o *orderedObj) set(k string, v *jsonNode) {
	if v == nil {
		v = rawNode([]byte("null"))
	}
	for i := range o.fields {
		if o.fields[i].Key == k {
			o.fields[i].Value = v
			return
		}
	}
	o.fields = append(o.fields, jsonField{Key: k, Value: v})
}

func (o *orderedObj) del(k string) {
	for i := range o.fields {
		if o.fields[i].Key == k {
			o.fields = append(o.fields[:i], o.fields[i+1:]...)
			return
		}
	}
}

func (o *orderedObj) dumps(indent int) string {
	var b strings.Builder
	if o == nil {
		return "null"
	}
	writeObj(&b, o, indent, 0)
	return b.String()
}

func rawNode(b []byte) *jsonNode {
	return &jsonNode{kind: nodeRaw, raw: append(json.RawMessage(nil), bytes.TrimSpace(b)...)}
}

func stringNode(s string) *jsonNode {
	var b strings.Builder
	writeJSONString(&b, s)
	return &jsonNode{kind: nodeRaw, raw: json.RawMessage(b.String())}
}

func intNode(v int) *jsonNode {
	return &jsonNode{kind: nodeRaw, raw: json.RawMessage(fmt.Sprintf("%d", v))}
}

func arrayNode(items []*jsonNode) *jsonNode {
	if items == nil {
		items = []*jsonNode{}
	}
	return &jsonNode{kind: nodeArray, arr: items}
}

func objectNode(o *orderedObj) *jsonNode {
	if o == nil {
		return rawNode([]byte("null"))
	}
	return &jsonNode{kind: nodeObject, obj: o}
}

func (n *jsonNode) isNull() bool {
	return n == nil || (n.kind == nodeRaw && bytes.Equal(bytes.TrimSpace(n.raw), []byte("null")))
}

func (n *jsonNode) asString() (string, bool) {
	if n == nil || n.kind != nodeRaw {
		return "", false
	}
	var s string
	if json.Unmarshal(n.raw, &s) != nil || len(n.raw) == 0 || n.raw[0] != '"' {
		return "", false
	}
	return s, true
}

func (n *jsonNode) asBool() (bool, bool) {
	if n == nil || n.kind != nodeRaw {
		return false, false
	}
	var b bool
	if json.Unmarshal(n.raw, &b) != nil {
		return false, false
	}
	return b, true
}

func (n *jsonNode) asObj() *orderedObj {
	if n == nil || n.kind != nodeObject {
		return nil
	}
	return n.obj
}

func (n *jsonNode) asArray() ([]*jsonNode, bool) {
	if n == nil || n.kind != nodeArray {
		return nil, false
	}
	return n.arr, true
}

func (n *jsonNode) dumps(indent int) string {
	var b strings.Builder
	writeNode(&b, n, indent, 0)
	return b.String()
}

func parseOrderedObj(b []byte) (*orderedObj, error) {
	n, err := parseJSONNode(b)
	if err != nil {
		return nil, err
	}
	if n.kind != nodeObject || n.obj == nil {
		return nil, fmt.Errorf("expected JSON object")
	}
	return n.obj, nil
}

func parseJSONNode(b []byte) (*jsonNode, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	node, err := decodeNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing tokens")
	}
	return node, nil
}

func decodeNode(dec *json.Decoder) (*jsonNode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, isDelim := tok.(json.Delim)
	if !isDelim {
		return scalarNode(tok)
	}
	switch d {
	case '{':
		o := newOrderedObj()
		for dec.More() {
			ktok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			k, ok := ktok.(string)
			if !ok {
				return nil, fmt.Errorf("expected string key")
			}
			val, err := decodeNode(dec)
			if err != nil {
				return nil, err
			}
			o.set(k, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return objectNode(o), nil
	case '[':
		var arr []*jsonNode
		for dec.More() {
			val, err := decodeNode(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return arrayNode(arr), nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %v", d)
	}
}

func scalarNode(tok json.Token) (*jsonNode, error) {
	switch v := tok.(type) {
	case nil:
		return rawNode([]byte("null")), nil
	case bool:
		if v {
			return rawNode([]byte("true")), nil
		}
		return rawNode([]byte("false")), nil
	case string:
		return stringNode(v), nil
	case json.Number:
		return rawNode([]byte(v.String())), nil
	default:
		return nil, fmt.Errorf("unexpected token %T", tok)
	}
}

func writeNode(b *strings.Builder, n *jsonNode, indent, level int) {
	if n == nil {
		b.WriteString("null")
		return
	}
	switch n.kind {
	case nodeRaw:
		b.Write(n.raw)
	case nodeArray:
		writeArr(b, n.arr, indent, level)
	case nodeObject:
		writeObj(b, n.obj, indent, level)
	}
}

func writeSepNL(b *strings.Builder, indent, level int) {
	if indent >= 0 {
		b.WriteByte('\n')
		b.WriteString(strings.Repeat(" ", indent*level))
	}
}

func writeArr(b *strings.Builder, arr []*jsonNode, indent, level int) {
	if len(arr) == 0 {
		b.WriteString("[]")
		return
	}
	sep := ", "
	if indent >= 0 {
		sep = ","
	}
	b.WriteByte('[')
	for i, e := range arr {
		if i > 0 {
			b.WriteString(sep)
		}
		writeSepNL(b, indent, level+1)
		writeNode(b, e, indent, level+1)
	}
	writeSepNL(b, indent, level)
	b.WriteByte(']')
}

func writeObj(b *strings.Builder, o *orderedObj, indent, level int) {
	if o == nil {
		b.WriteString("null")
		return
	}
	if len(o.fields) == 0 {
		b.WriteString("{}")
		return
	}
	sep := ", "
	if indent >= 0 {
		sep = ","
	}
	b.WriteByte('{')
	for i, f := range o.fields {
		if i > 0 {
			b.WriteString(sep)
		}
		writeSepNL(b, indent, level+1)
		writeJSONString(b, f.Key)
		b.WriteString(": ")
		writeNode(b, f.Value, indent, level+1)
	}
	writeSepNL(b, indent, level)
	b.WriteByte('}')
}

func writeJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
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
