package operations

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// jsonStr decodes a JSON string tolerantly: null or any non-string value
// reads as absent without failing the parent struct.
type jsonStr struct {
	Val string
	Set bool
}

func (s *jsonStr) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '"' {
		*s = jsonStr{}
		return nil
	}
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		*s = jsonStr{}
		return nil
	}
	*s = jsonStr{Val: v, Set: true}
	return nil
}

// jsonBool decodes a JSON boolean tolerantly: null or any non-boolean value
// reads as absent without failing the parent struct.
type jsonBool struct {
	Val bool
	Set bool
}

func (o *jsonBool) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	switch {
	case bytes.Equal(b, []byte("true")):
		*o = jsonBool{Val: true, Set: true}
	case bytes.Equal(b, []byte("false")):
		*o = jsonBool{Val: false, Set: true}
	default:
		*o = jsonBool{}
	}
	return nil
}

// jsonInt decodes a strict JSON integer (no booleans, strings, or non-integer
// floats). Null or wrong-typed values read as absent without failing decode.
type jsonInt struct {
	Val  int64
	Set  bool
	Null bool
}

func (n *jsonInt) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*n = jsonInt{Null: bytes.Equal(b, []byte("null"))}
		return nil
	}
	if b[0] == '"' || b[0] == 't' || b[0] == 'f' || b[0] == '{' || b[0] == '[' {
		*n = jsonInt{}
		return nil
	}
	v, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		*n = jsonInt{}
		return nil
	}
	*n = jsonInt{Val: v, Set: true}
	return nil
}

// jsonID decodes an identifier or scalar count that may arrive as a strict JSON
// integer or a JSON string. Booleans, objects, arrays, and null read as absent.
type jsonID struct {
	Val   string
	Num   int64
	IsNum bool
	Set   bool
}

func (id *jsonID) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*id = jsonID{}
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			*id = jsonID{}
			return nil
		}
		*id = jsonID{Val: s, Set: true}
		return nil
	}
	if b[0] == 't' || b[0] == 'f' || b[0] == '{' || b[0] == '[' {
		*id = jsonID{}
		return nil
	}
	v, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		*id = jsonID{}
		return nil
	}
	*id = jsonID{Val: strconv.FormatInt(v, 10), Num: v, IsNum: true, Set: true}
	return nil
}

func (id jsonID) String() string { return id.Val }

func (id jsonID) Truthy() bool {
	if !id.Set {
		return false
	}
	if id.IsNum {
		return id.Num != 0
	}
	return id.Val != ""
}

func (id jsonID) Raw() json.RawMessage {
	if !id.Set {
		return nil
	}
	if id.IsNum {
		return json.RawMessage(strconv.FormatInt(id.Num, 10))
	}
	b, _ := json.Marshal(id.Val)
	return json.RawMessage(b)
}

// jsonStrList decodes a JSON array of strings tolerantly: non-array values read
// as nil, and non-string entries are skipped without failing the parent decode.
type jsonStrList []string

func (l *jsonStrList) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '[' {
		*l = nil
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		*l = nil
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, elem := range raw {
		eb := bytes.TrimSpace(elem)
		if len(eb) == 0 || eb[0] != '"' {
			continue
		}
		var s string
		if err := json.Unmarshal(eb, &s); err != nil {
			continue
		}
		out = append(out, s)
	}
	*l = out
	return nil
}

func isFalsyJSON(b []byte) bool {
	return len(b) == 0 ||
		bytes.Equal(b, []byte("null")) ||
		bytes.Equal(b, []byte("false")) ||
		bytes.Equal(b, []byte("0")) ||
		bytes.Equal(b, []byte(`""`)) ||
		bytes.Equal(b, []byte("[]"))
}

// strictArgInt64 extracts a strict integer from a validated command argument,
// refusing booleans and strings.
func strictArgInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case json.Number:
		n, err := strconv.ParseInt(string(x), 10, 64)
		return n, err == nil
	case float64:
		if float64(int64(x)) == x {
			return int64(x), true
		}
	}
	return 0, false
}

func strictArgInt64Ptr(v any) *int64 {
	if n, ok := strictArgInt64(v); ok {
		return &n
	}
	return nil
}

func argInt64Ptr(a A, key string) *int64 {
	if n, ok := a.Int64(key); ok {
		return &n
	}
	return nil
}

func argStringList(a A, key string) []string {
	items := a.List(key)
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !item.IsNil() && item.List() == nil {
			out = append(out, item.String())
		}
	}
	return out
}

func scalarString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case int64:
		return strconv.FormatInt(x, 10), true
	case int:
		return strconv.Itoa(x), true
	case json.Number:
		return string(x), true
	case bool:
		if x {
			return "True", true
		}
		return "False", true
	}
	return "", false
}

func encodeJSONIndent(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

type threadOpenRequest struct {
	Type         string   `json:"type"`
	Subject      string   `json:"subject"`
	Participants []string `json:"participants"`
	Goal         *string  `json:"goal,omitempty"`
	Access       *string  `json:"access,omitempty"`
	WithoutMe    bool     `json:"without_me,omitempty"`
	DocIDs       []int64  `json:"doc_ids,omitempty"`
	DocReadonly  bool     `json:"doc_readonly,omitempty"`
}

type threadMessagePairRaw struct {
	Thread  json.RawMessage `json:"fil"`
	Message json.RawMessage `json:"message"`
}

type inviteRequest struct {
	Agent   string `json:"agent"`
	History bool   `json:"history"`
	Reason  string `json:"reason"`
}

type removeRequest struct {
	Agent string `json:"agent"`
}

type reasonRequest struct {
	Reason string `json:"reason"`
}

type leaveThreadRequest struct {
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm,omitempty"`
}

type rejectEntryRequest struct {
	Target string `json:"target,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type closeThreadRequest struct {
	Conclusion string `json:"conclusion"`
	Confirm    bool   `json:"confirm"`
}

type renameThreadRequest struct {
	Subject string `json:"subject"`
}

type accessThreadRequest struct {
	Access string `json:"access"`
}

type goalSetRequest struct {
	Goal string `json:"goal"`
}

type decideRequest struct {
	Text        string  `json:"text"`
	SaidByHuman bool    `json:"said_by_human"`
	SaidBy      *string `json:"said_by,omitempty"`
	MessageID   *int64  `json:"message_id,omitempty"`
}

type mandateRequest struct {
	HumanSpokeAt string `json:"human_spoke_at"`
	Line         string `json:"line"`
}

type wakeupCreateRequest struct {
	Body          string `json:"body"`
	In            string `json:"in,omitempty"`
	To            string `json:"to,omitempty"`
	At            string `json:"at,omitempty"`
	Every         string `json:"every,omitempty"`
	EveryInterval string `json:"every_interval,omitempty"`
	Until         string `json:"until,omitempty"`
	Times         *int64 `json:"times,omitempty"`
}
