package operations

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
)

// -- repositories / projects --

func extractProjectSheetRaw(raw any) *orderedMap[json.RawMessage] {
	var wrapper struct {
		Sheet json.RawMessage `json:"sheet"`
	}
	if decodeRawJSON(raw, &wrapper) == nil && isJSONObjectRaw(wrapper.Sheet) {
		var om orderedMap[json.RawMessage]
		if json.Unmarshal(wrapper.Sheet, &om) == nil {
			return &om
		}
	}
	return nil
}

func rawJSONBytes(raw any) []byte {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case json.RawMessage:
		return bytes.TrimSpace(v)
	case []byte:
		return bytes.TrimSpace(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		return bytes.TrimSpace(b)
	}
}

func rawHasNonNullField(raw any, key string) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(rawJSONBytes(raw), &obj) != nil {
		return false
	}
	val := bytes.TrimSpace(obj[key])
	return len(val) > 0 && !bytes.Equal(val, []byte("null"))
}

func rawArrayObjects(raw any, arrayKey string) []json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(rawJSONBytes(raw), &obj) != nil {
		return nil
	}
	var elems []json.RawMessage
	if json.Unmarshal(obj[arrayKey], &elems) != nil {
		return nil
	}
	out := make([]json.RawMessage, 0, len(elems))
	for _, el := range elems {
		if trimmed := bytes.TrimSpace(el); len(trimmed) > 0 && trimmed[0] == '{' {
			out = append(out, trimmed)
		}
	}
	return out
}

func rawArrayFieldFlags(raw any, arrayKey, fieldKey string) []bool {
	objs := rawArrayObjects(raw, arrayKey)
	flags := make([]bool, len(objs))
	for i, el := range objs {
		flags[i] = rawHasNonNullField(el, fieldKey)
	}
	return flags
}

// decodeProjectReply decodes a project/repository API reply into dst (an
// apiv3.* struct), falling back to field-wise tolerant decoding when an older
// server emits a scalar or false/null with a mismatched JSON type.
func decodeProjectReply(raw any, dst any) {
	trimmed := rawJSONBytes(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("false")) || dst == nil {
		return
	}
	if !hasNullArrayElement(trimmed) && json.Unmarshal(trimmed, dst) == nil {
		return
	}
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	decodeTolerantField(trimmed, rv.Elem())
}

func hasNullArrayElement(trimmed []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var stack []json.Delim
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		switch v := tok.(type) {
		case json.Delim:
			if v == '[' || v == '{' {
				stack = append(stack, v)
			} else if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case nil:
			if len(stack) > 0 && stack[len(stack)-1] == '[' {
				return true
			}
		}
	}
}

func decodeTolerantField(trimmed []byte, rv reflect.Value) {
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.Type().Elem().Kind() == reflect.Struct && trimmed[0] != '{' {
			return
		}
		elem := reflect.New(rv.Type().Elem())
		decodeTolerantField(trimmed, elem.Elem())
		rv.Set(elem)
	case reflect.Struct:
		decodeTolerantStruct(trimmed, rv)
	case reflect.Slice:
		decodeTolerantSlice(trimmed, rv)
	case reflect.Int, reflect.Int64:
		decodeTolerantInt(trimmed, rv)
	case reflect.Bool:
		decodeTolerantBool(trimmed, rv)
	case reflect.String:
		if s := unmarshalScalarString(trimmed); s != "" {
			rv.SetString(s)
		}
	}
}

func decodeTolerantStruct(trimmed []byte, rv reflect.Value) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(trimmed, &obj) != nil {
		return
	}
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			if rawField, ok := obj[name]; ok {
				decodeTolerantField(bytes.TrimSpace(rawField), rv.Field(i))
			}
		}
	}
}

func decodeTolerantSlice(trimmed []byte, rv reflect.Value) {
	var elems []json.RawMessage
	if json.Unmarshal(trimmed, &elems) != nil {
		return
	}
	isStructSlice := rv.Type().Elem().Kind() == reflect.Struct
	slice := reflect.MakeSlice(rv.Type(), 0, len(elems))
	for _, el := range elems {
		elTrim := bytes.TrimSpace(el)
		if len(elTrim) == 0 || bytes.Equal(elTrim, []byte("null")) {
			continue
		}
		if isStructSlice && elTrim[0] != '{' {
			continue
		}
		elemVal := reflect.New(rv.Type().Elem()).Elem()
		decodeTolerantField(elTrim, elemVal)
		slice = reflect.Append(slice, elemVal)
	}
	rv.Set(slice)
}

func decodeTolerantInt(trimmed []byte, rv reflect.Value) {
	var v int64
	if json.Unmarshal(trimmed, &v) == nil {
		rv.SetInt(v)
		return
	}
	if s := unmarshalScalarString(trimmed); s != "" {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
			rv.SetInt(parsed)
		}
	}
}

func decodeTolerantBool(trimmed []byte, rv reflect.Value) {
	var b bool
	if json.Unmarshal(trimmed, &b) == nil {
		rv.SetBool(b)
		return
	}
	var n float64
	if json.Unmarshal(trimmed, &n) == nil {
		rv.SetBool(n != 0)
		return
	}
	if s := strings.ToLower(strings.TrimSpace(unmarshalScalarString(trimmed))); s == "true" || s == "1" || s == "yes" {
		rv.SetBool(true)
	}
}

func unmarshalScalarString(trimmed []byte) string {
	var s string
	if json.Unmarshal(trimmed, &s) == nil {
		return s
	}
	var n int64
	if json.Unmarshal(trimmed, &n) == nil {
		return strconv.FormatInt(n, 10)
	}
	var f float64
	if json.Unmarshal(trimmed, &f) == nil {
		return formatPyFloat(f)
	}
	var b bool
	if json.Unmarshal(trimmed, &b) == nil {
		return strconv.FormatBool(b)
	}
	return ""
}
