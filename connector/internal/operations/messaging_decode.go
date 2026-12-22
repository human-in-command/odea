package operations

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// decodeMessagingReply converts an API response value into a typed shared
// apiv3 struct T, preserving the raw value for --json and falling back to
// tolerant decoding when an older server or malformed payload omits or
// mistypes fields or includes invalid array siblings.
func decodeMessagingReply[T any](r any) (T, any, error) {
	var zero T
	if r == nil {
		return zero, json.RawMessage("{}"), nil
	}
	b := rawBytesOf(r)
	if len(b) == 0 {
		return zero, nil, &OperationError{"AttributeError"}
	}
	if isFalsyJSON(b) {
		return zero, json.RawMessage("{}"), nil
	}
	if b[0] != '{' {
		return zero, nil, &OperationError{"AttributeError"}
	}
	var out T
	if !hasNullArrayElement(b) && json.Unmarshal(b, &out) == nil {
		return out, r, nil
	}
	out = zero
	rv := reflect.ValueOf(&out).Elem()
	decodeMessagingValue(b, rv)
	return out, r, nil
}

func getMessagingTyped[T any](g *Operations, path string) (T, any, error) {
	var zero T
	r, err := g.call("GET", path, nil)
	if err != nil {
		return zero, nil, err
	}
	return decodeMessagingReply[T](r)
}

func sendingMessagingTyped[T any](g *Operations, method, path string, body any) (T, any, error) {
	var zero T
	r, err := g.callTyped(method, path, body)
	if err != nil {
		return zero, nil, err
	}
	return decodeMessagingReply[T](r)
}

var (
	msgRawMessageType       = reflect.TypeOf(json.RawMessage(nil))
	messageAuthorType       = reflect.TypeOf((*apiv3.MessageAuthor)(nil)).Elem()
	announcementTakenByType = reflect.TypeOf((*apiv3.AnnouncementTakenBy)(nil)).Elem()
)

func decodeMessagingValue(trimmed []byte, rv reflect.Value) bool {
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false
	}
	if rv.Type() == msgRawMessageType {
		cp := make([]byte, len(trimmed))
		copy(cp, trimmed)
		rv.SetBytes(cp)
		return true
	}
	switch rv.Kind() {
	case reflect.Pointer:
		return decodeMessagingPointer(trimmed, rv)
	case reflect.Interface:
		return decodeMessagingInterface(trimmed, rv)
	case reflect.Struct:
		return decodeMessagingStruct(trimmed, rv)
	case reflect.Slice:
		return decodeMessagingSlice(trimmed, rv)
	case reflect.Map:
		return decodeMessagingMap(trimmed, rv)
	default:
		return decodeMessagingScalar(trimmed, rv)
	}
}

func decodeMessagingPointer(trimmed []byte, rv reflect.Value) bool {
	if rv.Type().Elem().Kind() == reflect.Struct && trimmed[0] != '{' {
		return false
	}
	elem := reflect.New(rv.Type().Elem())
	if !decodeMessagingValue(trimmed, elem.Elem()) {
		return false
	}
	rv.Set(elem)
	return true
}

func decodeMessagingMap(trimmed []byte, rv reflect.Value) bool {
	if trimmed[0] != '{' {
		return false
	}
	dst := reflect.New(rv.Type())
	if json.Unmarshal(trimmed, dst.Interface()) == nil {
		rv.Set(dst.Elem())
		return true
	}
	return false
}

func decodeMessagingScalar(trimmed []byte, rv reflect.Value) bool {
	switch rv.Kind() {
	case reflect.Int, reflect.Int64:
		if n, ok := parseStrictInt64Bytes(trimmed); ok {
			rv.SetInt(n)
			return true
		}
	case reflect.Bool:
		if bytes.Equal(trimmed, []byte("true")) {
			rv.SetBool(true)
			return true
		}
		if bytes.Equal(trimmed, []byte("false")) {
			rv.SetBool(false)
			return true
		}
	case reflect.String:
		if trimmed[0] == '"' {
			var s string
			if json.Unmarshal(trimmed, &s) == nil {
				rv.SetString(s)
				return true
			}
			return false
		}
		if n, ok := parseStrictInt64Bytes(trimmed); ok {
			rv.SetString(strconv.FormatInt(n, 10))
			return true
		}
	}
	return false
}

func decodeMessagingIDField(trimmed []byte, rv reflect.Value) bool {
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false
	}
	if rv.Kind() == reflect.Pointer {
		elem := reflect.New(rv.Type().Elem())
		if !decodeMessagingIDField(trimmed, elem.Elem()) {
			return false
		}
		rv.Set(elem)
		return true
	}
	if rv.Kind() == reflect.Int || rv.Kind() == reflect.Int64 {
		if n, ok := parseMessagingIDBytes(trimmed); ok {
			rv.SetInt(n)
			return true
		}
		return false
	}
	return decodeMessagingValue(trimmed, rv)
}

func isMessagingIDField(name string) bool {
	switch name {
	case "id", "thread_id", "message_id", "request_id", "reply_to",
		"liaison_thread_id", "session_id", "agent_id", "author_agent",
		"author_session", "invite_id", "invitation_id", "rejected_id",
		"system_message_id", "deck_id", "team_id", "target_agent_id",
		"owner_user_id", "user_id", "tool_account_id", "refers_to",
		"last_message_id", "last_visible_message_id", "reads_from",
		"received_upto", "number", "times", "max_times", "fire_count",
		"max_fires":
		return true
	}
	return false
}

func decodeMessagingInterface(trimmed []byte, rv reflect.Value) bool {
	if trimmed[0] != '{' {
		return false
	}
	switch rv.Type() {
	case messageAuthorType:
		var author apiv3.AgentIdentity
		if decodeMessagingStruct(trimmed, reflect.ValueOf(&author).Elem()) {
			rv.Set(reflect.ValueOf(&author))
			return true
		}
	case announcementTakenByType:
		if rawHasNonNullField(trimmed, "name") || rawHasNonNullField(trimmed, "handle") {
			var author apiv3.AgentIdentity
			if decodeMessagingStruct(trimmed, reflect.ValueOf(&author).Elem()) {
				rv.Set(reflect.ValueOf(&author))
				return true
			}
			return false
		}
		var sess apiv3.AnnouncementTakenBySession
		if decodeMessagingStruct(trimmed, reflect.ValueOf(&sess).Elem()) {
			rv.Set(reflect.ValueOf(sess))
			return true
		}
	}
	return false
}

func decodeMessagingStruct(trimmed []byte, rv reflect.Value) bool {
	if trimmed[0] != '{' {
		return false
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(trimmed, &obj) != nil {
		return false
	}
	decodeMessagingStructFields(obj, rv)
	return true
}

func decodeMessagingStructFields(obj map[string]json.RawMessage, rv reflect.Value) {
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		tag := f.Tag.Get("json")
		name := strings.Split(tag, ",")[0]
		if f.Anonymous && name == "" {
			fv := rv.Field(i)
			if fv.Kind() == reflect.Struct {
				decodeMessagingStructFields(obj, fv)
				continue
			}
		}
		if name != "" && name != "-" {
			if rawField, ok := obj[name]; ok {
				trimmed := bytes.TrimSpace(rawField)
				if isMessagingIDField(name) {
					decodeMessagingIDField(trimmed, rv.Field(i))
				} else {
					decodeMessagingValue(trimmed, rv.Field(i))
				}
			}
		}
	}
}

func decodeMessagingSlice(trimmed []byte, rv reflect.Value) bool {
	if trimmed[0] != '[' {
		return false
	}
	var elems []json.RawMessage
	if json.Unmarshal(trimmed, &elems) != nil {
		return false
	}
	elemKind := rv.Type().Elem().Kind()
	slice := reflect.MakeSlice(rv.Type(), 0, len(elems))
	for _, el := range elems {
		elTrim := bytes.TrimSpace(el)
		if len(elTrim) == 0 || bytes.Equal(elTrim, []byte("null")) {
			continue
		}
		if elemKind == reflect.Struct && elTrim[0] != '{' {
			continue
		}
		if elemKind == reflect.String && elTrim[0] != '"' {
			continue
		}
		if (elemKind == reflect.Int || elemKind == reflect.Int64) && !isStrictIntBytes(elTrim) {
			continue
		}
		elemVal := reflect.New(rv.Type().Elem()).Elem()
		if decodeMessagingValue(elTrim, elemVal) {
			slice = reflect.Append(slice, elemVal)
		}
	}
	rv.Set(slice)
	return true
}

func parseStrictInt64Bytes(trimmed []byte) (int64, bool) {
	if len(trimmed) == 0 {
		return 0, false
	}
	if trimmed[0] == '"' || trimmed[0] == 't' || trimmed[0] == 'f' || trimmed[0] == '{' || trimmed[0] == '[' {
		return 0, false
	}
	v, err := strconv.ParseInt(string(trimmed), 10, 64)
	return v, err == nil
}

func parseMessagingIDBytes(trimmed []byte) (int64, bool) {
	if n, ok := parseStrictInt64Bytes(trimmed); ok {
		return n, true
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' {
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			s = strings.TrimSpace(s)
			if s != "" {
				v, err := strconv.ParseInt(s, 10, 64)
				return v, err == nil
			}
		}
	}
	return 0, false
}

func isStrictIntBytes(trimmed []byte) bool {
	_, ok := parseStrictInt64Bytes(trimmed)
	return ok
}

func decodeStrictStringList(raw json.RawMessage) []string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil
	}
	var elems []json.RawMessage
	if json.Unmarshal(trimmed, &elems) != nil {
		return nil
	}
	out := make([]string, 0, len(elems))
	for _, el := range elems {
		elTrim := bytes.TrimSpace(el)
		if len(elTrim) == 0 || elTrim[0] != '"' {
			continue
		}
		var s string
		if json.Unmarshal(elTrim, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func msgRawFieldNullOrStrictInt(raw json.RawMessage, key string) (isNull bool, val int64, validInt bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false, 0, false
	}
	rawVal, exists := obj[key]
	if !exists {
		return false, 0, false
	}
	trimmed := bytes.TrimSpace(rawVal)
	if bytes.Equal(trimmed, []byte("null")) {
		return true, 0, false
	}
	v, ok := parseStrictInt64Bytes(trimmed)
	return false, v, ok
}

func msgRawFieldID(raw json.RawMessage, key string) (int64, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return 0, false
	}
	rawVal, exists := obj[key]
	if !exists {
		return 0, false
	}
	return parseMessagingIDBytes(bytes.TrimSpace(rawVal))
}

func msgRawObjectFieldID(raw json.RawMessage, objKey, idKey string) (int64, bool) {
	nested := msgRawNestedObject(raw, objKey)
	if len(nested) == 0 {
		return 0, false
	}
	return msgRawFieldID(nested, idKey)
}

func msgRawObjectFieldBool(rawObj json.RawMessage, objKey, boolKey string) bool {
	var outer map[string]json.RawMessage
	if json.Unmarshal(rawObj, &outer) != nil {
		return false
	}
	nested := bytes.TrimSpace(outer[objKey])
	if len(nested) == 0 || nested[0] != '{' {
		return false
	}
	var inner map[string]json.RawMessage
	if json.Unmarshal(nested, &inner) != nil {
		return false
	}
	return bytes.Equal(bytes.TrimSpace(inner[boolKey]), []byte("true"))
}

func msgRawNestedObject(raw json.RawMessage, key string) json.RawMessage {
	var outer map[string]json.RawMessage
	if json.Unmarshal(raw, &outer) != nil {
		return nil
	}
	nested := bytes.TrimSpace(outer[key])
	if len(nested) == 0 || nested[0] != '{' {
		return nil
	}
	return nested
}

func msgRawHasStringField(raw json.RawMessage, key string) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false
	}
	val := bytes.TrimSpace(obj[key])
	if len(val) == 0 || val[0] != '"' {
		return false
	}
	var s string
	return json.Unmarshal(val, &s) == nil
}

func msgRawString(raw json.RawMessage, key string) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	val := bytes.TrimSpace(obj[key])
	if len(val) == 0 || val[0] != '"' {
		return ""
	}
	var s string
	if json.Unmarshal(val, &s) != nil {
		return ""
	}
	return s
}

func msgRawBool(raw json.RawMessage, key string) (bool, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false, false
	}
	val := bytes.TrimSpace(obj[key])
	if bytes.Equal(val, []byte("true")) {
		return true, true
	}
	if bytes.Equal(val, []byte("false")) {
		return false, true
	}
	return false, false
}

func msgRawObjectFieldString(raw json.RawMessage, objKey, strKey string) string {
	nested := msgRawNestedObject(raw, objKey)
	if len(nested) == 0 {
		return ""
	}
	return msgRawString(nested, strKey)
}

func msgRawObjectFieldStrictInt(raw json.RawMessage, objKey, intKey string) (isNull bool, val int64, validInt bool) {
	nested := msgRawNestedObject(raw, objKey)
	if len(nested) == 0 {
		return false, 0, false
	}
	return msgRawFieldNullOrStrictInt(nested, intKey)
}
