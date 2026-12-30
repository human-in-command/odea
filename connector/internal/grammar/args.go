package grammar

import (
	"encoding/json"
	"strconv"
	"strings"
)

type argKind uint8

const (
	kindNil argKind = iota
	kindString
	kindInt64
	kindNumber
	kindBool
	kindList
)

type ArgValue struct {
	kind argKind
	str  string
	i64  int64
	num  json.Number
	flag bool
	list []ArgValue
}

type Args map[string]ArgValue

func Str(s string) ArgValue { return ArgValue{kind: kindString, str: s} }

func Int64(n int64) ArgValue { return ArgValue{kind: kindInt64, i64: n} }

func Bool(b bool) ArgValue { return ArgValue{kind: kindBool, flag: b} }

func List(items ...ArgValue) ArgValue {
	if len(items) == 0 {
		return ArgValue{kind: kindList, list: []ArgValue{}}
	}
	return ArgValue{kind: kindList, list: items}
}

func StrList(items ...string) ArgValue {
	out := make([]ArgValue, len(items))
	for i, s := range items {
		out[i] = Str(s)
	}
	return ArgValue{kind: kindList, list: out}
}

func argFromNumber(n any) ArgValue {
	switch x := n.(type) {
	case int64:
		return ArgValue{kind: kindInt64, i64: x}
	case json.Number:
		return ArgValue{kind: kindNumber, num: x}
	}
	return ArgValue{}
}

func (v ArgValue) IsNil() bool { return v.kind == kindNil }

func (v ArgValue) Str() (string, bool) {
	if v.kind == kindString {
		return v.str, true
	}
	return "", false
}

func (v ArgValue) String() string {
	switch v.kind {
	case kindString:
		return v.str
	case kindInt64:
		return strconv.FormatInt(v.i64, 10)
	case kindNumber:
		return v.num.String()
	case kindBool:
		if v.flag {
			return "True"
		}
		return "False"
	default:
		return ""
	}
}

func (v ArgValue) IsTruthy() bool {
	switch v.kind {
	case kindNil:
		return false
	case kindBool:
		return v.flag
	case kindString:
		return v.str != ""
	case kindInt64:
		return v.i64 != 0
	case kindNumber:
		f, err := v.num.Float64()
		return err != nil || f != 0
	case kindList:
		return len(v.list) > 0
	default:
		return false
	}
}

func (v ArgValue) Int64() (int64, bool) {
	switch v.kind {
	case kindInt64:
		return v.i64, true
	case kindNumber:
		raw := string(v.num)
		if strings.ContainsAny(raw, ".eE") {
			return 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func (v ArgValue) List() []ArgValue {
	if v.kind == kindList {
		if v.list == nil {
			return []ArgValue{}
		}
		return v.list
	}
	return nil
}

func (v ArgValue) ToAny() any {
	switch v.kind {
	case kindString:
		return v.str
	case kindInt64:
		return v.i64
	case kindNumber:
		return v.num
	case kindBool:
		return v.flag
	case kindList:
		out := make([]any, len(v.list))
		for i, item := range v.list {
			out[i] = item.ToAny()
		}
		return out
	default:
		return nil
	}
}

func (v ArgValue) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case kindString:
		return json.Marshal(v.str)
	case kindInt64:
		return strconv.AppendInt(nil, v.i64, 10), nil
	case kindNumber:
		return []byte(v.num), nil
	case kindBool:
		if v.flag {
			return []byte("true"), nil
		}
		return []byte("false"), nil
	case kindList:
		if len(v.list) == 0 {
			return []byte("[]"), nil
		}
		return json.Marshal(v.list)
	default:
		return []byte("null"), nil
	}
}

func (a Args) Has(k string) bool {
	v, ok := a[k]
	return ok && v.kind != kindNil
}

func (a Args) String(k string) string { return a[k].String() }

func (a Args) Bool(k string) bool { return a[k].IsTruthy() }

func (a Args) Int64(k string) (int64, bool) { return a[k].Int64() }

func (a Args) List(k string) []ArgValue { return a[k].List() }

func (a Args) Any(k string) any { return a[k].ToAny() }

func (a Args) Set(k string, v ArgValue) {
	if a != nil {
		a[k] = v
	}
}

func (a Args) SetString(k, v string) {
	if a != nil {
		a[k] = Str(v)
	}
}

func (a Args) Delete(k string) { delete(a, k) }

func isTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case int64:
		return x != 0
	case int:
		return x != 0
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	}
	return true
}
