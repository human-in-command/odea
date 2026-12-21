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

// jsonObj decodes a nested JSON object tolerantly: null or any non-object value
// reads as absent (Set: false) without failing the parent struct.
type jsonObj[T any] struct {
	Val T
	Set bool
}

func (o *jsonObj[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '{' {
		var zero T
		o.Val = zero
		o.Set = false
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		var zero T
		o.Val = zero
		o.Set = false
		return nil
	}
	o.Val = v
	o.Set = true
	return nil
}

// jsonObjList decodes a JSON array of objects tolerantly: non-array values read
// as nil, and non-object entries are skipped without creating phantom entries.
type jsonObjList[T any] []T

func (l *jsonObjList[T]) UnmarshalJSON(data []byte) error {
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
	out := make([]T, 0, len(raw))
	for _, elem := range raw {
		eb := bytes.TrimSpace(elem)
		if len(eb) == 0 || eb[0] != '{' {
			continue
		}
		var item T
		if err := json.Unmarshal(eb, &item); err != nil {
			continue
		}
		out = append(out, item)
	}
	*l = out
	return nil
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

// decodeReply converts an API response value (such as *pyjson.Object, nil, or
// json.RawMessage) into a typed struct T, preserving the raw value for --json.
// Falsy non-object values (nil, false, 0, "", []) decode as an empty object;
// any other non-object value returns OperationError{"AttributeError"}.
func decodeReply[T any](r any) (T, any, error) {
	var zero T
	if r == nil {
		return zero, json.RawMessage("{}"), nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return zero, nil, &OperationError{"AttributeError"}
	}
	b = bytes.TrimSpace(b)
	if isFalsyJSON(b) {
		return zero, json.RawMessage("{}"), nil
	}
	if len(b) == 0 || b[0] != '{' {
		return zero, nil, &OperationError{"AttributeError"}
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero, nil, err
	}
	return out, r, nil
}

func getTyped[T any](g *Operations, path string) (T, any, error) {
	var zero T
	r, err := g.call("GET", path, nil)
	if err != nil {
		return zero, nil, err
	}
	return decodeReply[T](r)
}

func sendingTyped[T any](g *Operations, method, path string, body any) (T, any, error) {
	var zero T
	r, err := g.callTyped(method, path, body)
	if err != nil {
		return zero, nil, err
	}
	return decodeReply[T](r)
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

func extractArgStringList(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := scalarString(item); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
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

type threadOpenResponse struct {
	ID        jsonID                    `json:"id"`
	Subject   jsonStr                   `json:"subject"`
	Hint      jsonStr                   `json:"hint"`
	Reminders jsonObjList[reminderItem] `json:"reminders"`
}

type threadMessagePairRaw struct {
	Thread  any `json:"fil"`
	Message any `json:"message"`
}

type inviteRequest struct {
	Agent   string `json:"agent"`
	History bool   `json:"history"`
	Reason  string `json:"reason"`
}

type inviteResponse struct {
	Participant       jsonObj[whoInfo] `json:"participant"`
	PendingInvitation jsonBool         `json:"pending_invitation"`
	Pending           jsonBool         `json:"pending"`
	Added             jsonBool         `json:"added"`
	Warning           jsonStr          `json:"warning"`
}

type removeRequest struct {
	Agent string `json:"agent"`
}

type removeResponse struct {
	Removed jsonStr `json:"removed"`
}

type reasonRequest struct {
	Reason string `json:"reason"`
}

type askEntryResponse struct {
	Free    jsonBool        `json:"free"`
	Channel jsonStr         `json:"channel"`
	Warned  json.RawMessage `json:"warned"`
}

type rejectEntryRequest struct {
	Target string `json:"target,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type rejectEntryResponse struct {
	Warned jsonStr `json:"warned"`
}

type closeThreadRequest struct {
	Conclusion string `json:"conclusion"`
	Confirm    bool   `json:"confirm"`
}

type threadSubjectResponse struct {
	Subject jsonStr `json:"subject"`
}

type renameThreadRequest struct {
	Subject string `json:"subject"`
}

type accessThreadRequest struct {
	Access string `json:"access"`
}

type accessThreadResponse struct {
	Changed jsonBool `json:"changed"`
}

type leaveThreadResponse struct {
	CarriedAway     jsonStrList `json:"carried_away"`
	CreatorPassedTo jsonStr     `json:"creator_passed_to"`
	MandateLifted   jsonBool    `json:"mandate_lifted"`
}

type goalSetRequest struct {
	Goal string `json:"goal"`
}

type goalResponse struct {
	Subject   jsonStr  `json:"subject"`
	Goal      jsonStr  `json:"goal"`
	Confirmed jsonBool `json:"confirmed"`
	Hint      jsonStr  `json:"hint"`
}

type decisionSaidBy struct {
	Name jsonStr `json:"name"`
}

type decisionItem struct {
	ID          jsonID                  `json:"id"`
	CreatedAt   jsonStr                 `json:"created_at"`
	Author      jsonStr                 `json:"author"`
	SaidByHuman jsonBool                `json:"said_by_human"`
	SaidBy      jsonObj[decisionSaidBy] `json:"said_by"`
	Text        jsonStr                 `json:"text"`
}

type decisionsListResponse struct {
	Items jsonObjList[decisionItem] `json:"items"`
}

type decideRequest struct {
	Text        string  `json:"text"`
	SaidByHuman bool    `json:"said_by_human"`
	SaidBy      *string `json:"said_by,omitempty"`
	MessageID   *int64  `json:"message_id,omitempty"`
}

type idResponse struct {
	ID jsonID `json:"id"`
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

type wakeupCreateResponse struct {
	Line jsonStr `json:"line"`
}

type wakeupItem struct {
	Number    jsonID  `json:"number"`
	State     jsonStr `json:"state"`
	NextLabel jsonStr `json:"next_label"`
	EndReason jsonStr `json:"end_reason"`
	Cadence   jsonStr `json:"cadence"`
	Times     jsonID  `json:"times"`
	MaxTimes  jsonID  `json:"max_times"`
	SetBy     jsonStr `json:"set_by"`
	Body      jsonStr `json:"body"`
}

type wakesListResponse struct {
	Items jsonObjList[wakeupItem] `json:"items"`
}
