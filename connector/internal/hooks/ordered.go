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
	Value *Node
}

// Object is a JSON object whose keys keep their insertion order.
type Object struct {
	fields []jsonField
}

// Node represents a JSON value inside an ordered Object or array.
type Node struct {
	kind nodeKind
	raw  json.RawMessage
	arr  []*Node
	obj  *Object
}

// NewObject returns an empty ordered JSON object.
func NewObject() *Object { return &Object{} }

// Keys returns the object's keys in insertion order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.fields))
	for i, f := range o.fields {
		out[i] = f.Key
	}
	return out
}

// Len returns the number of fields in the object.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.fields)
}

// Has reports whether key k is present in the object.
func (o *Object) Has(k string) bool {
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

// Get returns the node stored under key k and whether it was found.
func (o *Object) Get(k string) (*Node, bool) {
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

// Set updates key k in place if present, or appends it at the end.
func (o *Object) Set(k string, v *Node) {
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

// Del removes key k from the object while keeping the remaining keys' order.
func (o *Object) Del(k string) {
	if o == nil {
		return
	}
	for i := range o.fields {
		if o.fields[i].Key == k {
			o.fields = append(o.fields[:i], o.fields[i+1:]...)
			return
		}
	}
}

// Dumps serializes the object with the requested space indentation (-1 for compact).
func (o *Object) Dumps(indent int) string {
	var b strings.Builder
	if o == nil {
		return "null"
	}
	writeObj(&b, o, indent, 0)
	return b.String()
}

func rawNode(b []byte) *Node {
	return &Node{kind: nodeRaw, raw: append(json.RawMessage(nil), bytes.TrimSpace(b)...)}
}

// StringNode returns a JSON string node.
func StringNode(s string) *Node {
	var b strings.Builder
	writeJSONString(&b, s)
	return &Node{kind: nodeRaw, raw: json.RawMessage(b.String())}
}

// IntNode returns a JSON integer node.
func IntNode(v int) *Node {
	return &Node{kind: nodeRaw, raw: json.RawMessage(fmt.Sprintf("%d", v))}
}

// BoolNode returns a JSON boolean node.
func BoolNode(v bool) *Node {
	if v {
		return rawNode([]byte("true"))
	}
	return rawNode([]byte("false"))
}

// ArrayNode returns a JSON array node.
func ArrayNode(items []*Node) *Node {
	if items == nil {
		items = []*Node{}
	}
	return &Node{kind: nodeArray, arr: items}
}

// ObjectNode wraps an Object as a Node (or returns a null node if o is nil).
func ObjectNode(o *Object) *Node {
	if o == nil {
		return rawNode([]byte("null"))
	}
	return &Node{kind: nodeObject, obj: o}
}

// IsNull reports whether the node is nil or JSON null.
func (n *Node) IsNull() bool {
	return n == nil || (n.kind == nodeRaw && bytes.Equal(bytes.TrimSpace(n.raw), []byte("null")))
}

// AsString returns the string value if the node is a JSON string.
func (n *Node) AsString() (string, bool) {
	if n == nil || n.kind != nodeRaw {
		return "", false
	}
	var s string
	if json.Unmarshal(n.raw, &s) != nil || len(n.raw) == 0 || n.raw[0] != '"' {
		return "", false
	}
	return s, true
}

// AsBool returns the boolean value if the node is a JSON boolean.
func (n *Node) AsBool() (bool, bool) {
	if n == nil || n.kind != nodeRaw {
		return false, false
	}
	var b bool
	if json.Unmarshal(n.raw, &b) != nil {
		return false, false
	}
	return b, true
}

// AsObject returns the underlying Object if the node is a JSON object.
func (n *Node) AsObject() *Object {
	if n == nil || n.kind != nodeObject {
		return nil
	}
	return n.obj
}

// AsArray returns the elements if the node is a JSON array.
func (n *Node) AsArray() ([]*Node, bool) {
	if n == nil || n.kind != nodeArray {
		return nil, false
	}
	return n.arr, true
}

// Dumps serializes the node with the requested space indentation (-1 for compact).
func (n *Node) Dumps(indent int) string {
	var b strings.Builder
	writeNode(&b, n, indent, 0)
	return b.String()
}

// ParseObject parses a JSON object while preserving field order and raw numbers.
func ParseObject(b []byte) (*Object, error) {
	n, err := parseJSONNode(b)
	if err != nil {
		return nil, err
	}
	if n.kind != nodeObject || n.obj == nil {
		return nil, fmt.Errorf("expected JSON object")
	}
	return n.obj, nil
}

func parseJSONNode(b []byte) (*Node, error) {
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

func decodeNode(dec *json.Decoder) (*Node, error) {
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
		o := NewObject()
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
			o.Set(k, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return ObjectNode(o), nil
	case '[':
		var arr []*Node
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
		return ArrayNode(arr), nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %v", d)
	}
}

func scalarNode(tok json.Token) (*Node, error) {
	switch v := tok.(type) {
	case nil:
		return rawNode([]byte("null")), nil
	case bool:
		return BoolNode(v), nil
	case string:
		return StringNode(v), nil
	case json.Number:
		return rawNode([]byte(v.String())), nil
	default:
		return nil, fmt.Errorf("unexpected token %T", tok)
	}
}

func writeNode(b *strings.Builder, n *Node, indent, level int) {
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

func writeArr(b *strings.Builder, arr []*Node, indent, level int) {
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

func writeObj(b *strings.Builder, o *Object, indent, level int) {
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
