package providers

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"

	"odea/connector/internal/machine"
)

// A legacy field of another JSON type reads as absent here, instead of failing the enclosing struct.
type jsonFloat struct {
	val float64
	ok  bool
}

func (n *jsonFloat) UnmarshalJSON(data []byte) error {
	*n = jsonFloat{}
	s := strings.TrimSpace(string(data))
	if s == "" || s[0] == '"' || s == "null" || s == "true" || s == "false" || s[0] == '{' || s[0] == '[' {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	n.val = f
	n.ok = true
	return nil
}

func (n jsonFloat) nonNeg() (float64, bool) {
	return n.val, n.ok && n.val >= 0
}

// A legacy field of another JSON type reads as absent here, instead of failing the enclosing struct.
type jsonInt64 struct {
	val int64
	ok  bool
}

func (n *jsonInt64) UnmarshalJSON(data []byte) error {
	*n = jsonInt64{}
	s := strings.TrimSpace(string(data))
	if s == "" || strings.ContainsAny(s, "\".eE") || s == "null" || s == "true" || s == "false" || s[0] == '{' || s[0] == '[' {
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	n.val = v
	n.ok = true
	return nil
}

// A legacy field of another JSON type reads as absent here, instead of failing the enclosing struct.
type jsonString string

func (j *jsonString) UnmarshalJSON(data []byte) error {
	var str string
	if json.Unmarshal(data, &str) == nil {
		*j = jsonString(str)
	} else {
		*j = ""
	}
	return nil
}

// A legacy field of another JSON type reads as false here, instead of failing the enclosing struct.
type jsonBool bool

func (b *jsonBool) UnmarshalJSON(data []byte) error {
	var v bool
	if json.Unmarshal(data, &v) == nil {
		*b = jsonBool(v)
	} else {
		*b = false
	}
	return nil
}

func resetFromRaw(raw json.RawMessage) string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte("false")) ||
		bytes.Equal(b, []byte(`""`)) || bytes.Equal(b, []byte("0")) {
		return ""
	}
	if bytes.Equal(b, []byte("true")) {
		return "True"
	}
	if b[0] == '"' {
		var str string
		if json.Unmarshal(b, &str) == nil {
			return str
		}
		return ""
	}
	if b[0] == '{' || b[0] == '[' {
		var emptyObj map[string]json.RawMessage
		if b[0] == '{' && json.Unmarshal(b, &emptyObj) == nil && len(emptyObj) == 0 {
			return ""
		}
		var emptyArr []json.RawMessage
		if b[0] == '[' && json.Unmarshal(b, &emptyArr) == nil && len(emptyArr) == 0 {
			return ""
		}
		return string(b)
	}
	if f, err := strconv.ParseFloat(string(b), 64); err == nil && f == 0 {
		return ""
	}
	return string(b)
}

func readJSONInto(path string, dst any) bool {
	b, err := os.ReadFile(machine.Expand(path))
	if err != nil {
		return false
	}
	return json.Unmarshal(b, dst) == nil
}

func valueOr(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
