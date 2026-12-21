package operations

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// decodeRawJSON decodes an arbitrary response value (such as *pyjson.Object,
// map[string]any, json.RawMessage, or struct) into dst.
func decodeRawJSON(raw any, dst any) error {
	if raw == nil {
		return nil
	}
	var data []byte
	switch v := raw.(type) {
	case json.RawMessage:
		data = v
	case []byte:
		data = v
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return err
		}
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	return json.Unmarshal(trimmed, dst)
}

func isJSONObjectRaw(raw any) bool {
	if raw == nil {
		return false
	}
	var data []byte
	switch v := raw.(type) {
	case json.RawMessage:
		data = v
	case []byte:
		data = v
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return false
		}
	}
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

func orElseRaw(raw any) any {
	if raw == nil {
		return json.RawMessage("{}")
	}
	if b, ok := raw.(bool); ok && !b {
		return json.RawMessage("{}")
	}
	return raw
}

func (g *Operations) getRuntime(path string, dst any) (any, error) {
	r, err := g.call("GET", path, nil)
	if err != nil {
		return nil, err
	}
	if isFalsyJSONRaw(r) {
		if dst != nil {
			_ = decodeRawJSON(json.RawMessage("{}"), dst)
		}
		return json.RawMessage("{}"), nil
	}
	if r != nil && !isJSONObjectRaw(r) {
		return nil, &OperationError{"AttributeError"}
	}
	if dst != nil {
		_ = decodeRawJSON(r, dst)
	}
	return orElseRaw(r), nil
}

func isFalsyJSONRaw(raw any) bool {
	if raw == nil {
		return true
	}
	var data []byte
	switch v := raw.(type) {
	case json.RawMessage:
		data = v
	case []byte:
		data = v
	default:
		var err error
		data, err = json.Marshal(v)
		if err != nil {
			return true
		}
	}
	return isFalsyJSON(bytes.TrimSpace(data))
}

// laxFloat decodes a strict JSON number (int or float, never bool or string).
type laxFloat struct {
	val float64
	ok  bool
}

func (f *laxFloat) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		f.val, f.ok = 0, false
		return nil
	}
	if b[0] != '-' && (b[0] < '0' || b[0] > '9') {
		f.val, f.ok = 0, false
		return nil
	}
	v, err := strconv.ParseFloat(string(b), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		f.val, f.ok = 0, false
		return nil
	}
	f.val, f.ok = v, true
	return nil
}

func (f laxFloat) Float64() (float64, bool) { return f.val, f.ok }

func formatPyFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	i := strings.IndexByte(e, 'e')
	exp, _ := strconv.Atoi(e[i+1:])
	if exp >= -4 && exp < 16 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.ContainsAny(s, ".") {
			s += ".0"
		}
		return s
	}
	return e
}

func formatThousands(n int64) string {
	raw := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign, raw = "-", raw[1:]
	}
	var b strings.Builder
	for i, c := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return sign + b.String()
}

func trimPySpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x1f',
			'\u0085', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000':
			return true
		}
		return r >= '\u2000' && r <= '\u200a'
	})
}

func truthyVal(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i != 0
		}
		if f, err := x.Float64(); err == nil {
			return f != 0
		}
		return false
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case []int64:
		return len(x) > 0
	default:
		var raw json.RawMessage
		if data, err := json.Marshal(x); err == nil {
			raw = bytes.TrimSpace(data)
			return len(raw) > 0 && !bytes.Equal(raw, []byte("null")) && !bytes.Equal(raw, []byte("{}")) && !bytes.Equal(raw, []byte("[]"))
		}
		return true
	}
}

func strVal(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return formatPyFloat(x)
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "True"
		}
		return "False"
	default:
		return ""
	}
}

func intArg(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		if x == float64(int64(x)) {
			return int(x), true
		}
	case json.Number:
		if !strings.ContainsAny(string(x), ".eE") {
			if n, err := strconv.Atoi(string(x)); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

// orderedKV holds a key-value pair decoded from a JSON object in wire order.
type orderedKV[T any] struct {
	Key string
	Val T
}

// orderedMap decodes a JSON object preserving key order and skipping malformed values.
type orderedMap[T any] struct {
	entries []orderedKV[T]
	byKey   map[string]T
}

func (m *orderedMap[T]) UnmarshalJSON(data []byte) error {
	b := bytes.TrimSpace(data)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '{' {
		m.entries = nil
		m.byKey = nil
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil
	}
	m.entries = nil
	m.byKey = make(map[string]T)
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			break
		}
		k, ok := kTok.(string)
		if !ok {
			break
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			break
		}
		var val T
		if json.Unmarshal(raw, &val) != nil {
			continue
		}
		if _, exists := m.byKey[k]; !exists {
			m.entries = append(m.entries, orderedKV[T]{Key: k, Val: val})
		} else {
			for idx := range m.entries {
				if m.entries[idx].Key == k {
					m.entries[idx].Val = val
					break
				}
			}
		}
		m.byKey[k] = val
	}
	return nil
}

// -- machines, spawn, terminate, handoff --

type machinesResponse struct {
	Machines laxSlice[machineInfo] `json:"machines"`
	Items    laxSlice[machineInfo] `json:"items"`
}

type machineInfo struct {
	absent        bool
	Machine       laxString                     `json:"machine"`
	System        *machineSystem                `json:"system"`
	Connector     *machineConnector             `json:"connector"`
	Installations laxSlice[machineInstallation] `json:"installations"`
	Sessions      laxSlice[json.RawMessage]     `json:"sessions"`
}

func (m *machineInfo) UnmarshalJSON(data []byte) error {
	type rawMachine machineInfo
	return unmarshalObjectOrAbsent(data, (*rawMachine)(m), &m.absent)
}

func (m *machineInfo) present() bool { return !m.absent }

type machineSystem struct {
	absent  bool
	OS      laxString `json:"os"`
	Version laxString `json:"version"`
	Arch    laxString `json:"arch"`
}

func (s *machineSystem) UnmarshalJSON(data []byte) error {
	type rawSystem machineSystem
	return unmarshalObjectOrAbsent(data, (*rawSystem)(s), &s.absent)
}

type machineConnector struct {
	absent  bool
	Version laxString `json:"version"`
	Alive   laxBool   `json:"alive"`
}

func (c *machineConnector) UnmarshalJSON(data []byte) error {
	type rawConn machineConnector
	return unmarshalObjectOrAbsent(data, (*rawConn)(c), &c.absent)
}

type machineInstallation struct {
	absent            bool
	Tool              laxString                    `json:"tool"`
	Version           laxString                    `json:"version"`
	State             laxString                    `json:"state"`
	AgoraModel        laxString                    `json:"agora_model"`
	Capabilities      *installationCapabilities    `json:"capabilities"`
	Declaration       *installationDeclaration     `json:"declaration"`
	ModelDescriptions map[string]*modelDescription `json:"model_descriptions"`
}

func (i *machineInstallation) UnmarshalJSON(data []byte) error {
	type rawInst machineInstallation
	return unmarshalObjectOrAbsent(data, (*rawInst)(i), &i.absent)
}

func (i *machineInstallation) present() bool { return !i.absent }

type installationCapabilities struct {
	absent bool
	Spawn  *capabilityEntry `json:"odea/host.session.spawn"`
}

func (c *installationCapabilities) UnmarshalJSON(data []byte) error {
	type rawCaps installationCapabilities
	return unmarshalObjectOrAbsent(data, (*rawCaps)(c), &c.absent)
}

type capabilityEntry struct {
	absent bool
	State  laxString `json:"state"`
	Reason laxString `json:"reason"`
	Via    laxString `json:"via"`
}

func (c *capabilityEntry) UnmarshalJSON(data []byte) error {
	type rawCap capabilityEntry
	return unmarshalObjectOrAbsent(data, (*rawCap)(c), &c.absent)
}

type installationDeclaration struct {
	absent bool
	Models laxSlice[declaredModel] `json:"models"`
}

func (d *installationDeclaration) UnmarshalJSON(data []byte) error {
	type rawDecl installationDeclaration
	return unmarshalObjectOrAbsent(data, (*rawDecl)(d), &d.absent)
}

type declaredModel struct {
	absent  bool
	ID      laxString `json:"id"`
	Default laxBool   `json:"default"`
	Window  strictInt `json:"window"`
}

func (m *declaredModel) UnmarshalJSON(data []byte) error {
	type rawModel declaredModel
	return unmarshalObjectOrAbsent(data, (*rawModel)(m), &m.absent)
}

func (m *declaredModel) present() bool { return !m.absent }

type modelDescription struct {
	absent      bool
	Rank        strictInt `json:"rank"`
	Cost        laxString `json:"cost"`
	Benchmark   laxString `json:"benchmark"`
	Description laxString `json:"description"`
}

func (d *modelDescription) UnmarshalJSON(data []byte) error {
	type rawDesc modelDescription
	return unmarshalObjectOrAbsent(data, (*rawDesc)(d), &d.absent)
}

type servedVersionsResponse struct {
	Version  laxString                  `json:"version"`
	Machines json.RawMessage            `json:"machines"`
	Targets  map[string]json.RawMessage `json:"targets"`
}

type launchRequestBody struct {
	Machine          any             `json:"machine"`
	Tool             any             `json:"tool,omitempty"`
	Role             any             `json:"role"`
	Level            any             `json:"level,omitempty"`
	Repository       any             `json:"repository,omitempty"`
	Folder           any             `json:"folder,omitempty"`
	Model            *string         `json:"model,omitempty"`
	Reasoning        any             `json:"reasoning,omitempty"`
	Isolation        any             `json:"isolation,omitempty"`
	Confirm          bool            `json:"confirm,omitempty"`
	ConfirmExhausted bool            `json:"confirm_exhausted,omitempty"`
	ConfirmRunning   bool            `json:"confirm_running,omitempty"`
	ApprovedBy       any             `json:"approved_by,omitempty"`
	Because          any             `json:"because,omitempty"`
	DocIDs           []int64         `json:"doc_ids,omitempty"`
	DocReadonly      bool            `json:"doc_readonly,omitempty"`
	Brief            string          `json:"brief,omitempty"`
	OutputSchema     json.RawMessage `json:"output_schema,omitempty"`
	NewThread        *newThreadBody  `json:"new_thread,omitempty"`
	ThreadID         any             `json:"thread_id,omitempty"`
}

type newThreadBody struct {
	Subject any `json:"subject"`
	Goal    any `json:"goal,omitempty"`
}

type handoffRequestBody struct {
	Reason           any     `json:"reason,omitempty"`
	Tool             any     `json:"tool,omitempty"`
	Model            *string `json:"model,omitempty"`
	Reasoning        any     `json:"reasoning,omitempty"`
	Level            any     `json:"level,omitempty"`
	Confirm          bool    `json:"confirm,omitempty"`
	ConfirmExhausted bool    `json:"confirm_exhausted,omitempty"`
	ConfirmRunning   bool    `json:"confirm_running,omitempty"`
	ApprovedBy       any     `json:"approved_by,omitempty"`
}

type spawnResponse struct {
	Action        *spawnAction              `json:"action"`
	ID            strictInt                 `json:"id"`
	State         laxString                 `json:"state"`
	ThreadID      strictInt                 `json:"thread_id"`
	BriefMsgID    strictInt                 `json:"brief_message_id"`
	AttachedDocs  laxSlice[json.RawMessage] `json:"attached_docs"`
	Tool          laxString                 `json:"tool"`
	LevelFallback *levelFallbackInfo        `json:"level_fallback"`
	Warning       laxString                 `json:"warning"`
	AccountLabel  laxString                 `json:"account_label"`
	Provider      laxString                 `json:"provider"`
	Model         laxString                 `json:"model"`
}

type spawnAction struct {
	absent     bool
	ID         strictInt        `json:"id"`
	State      laxString        `json:"state"`
	ThreadID   strictInt        `json:"thread_id"`
	BriefMsgID strictInt        `json:"brief_message_id"`
	Tool       laxString        `json:"tool"`
	Parameters *spawnParameters `json:"parameters"`
	ParamsFr   *spawnParamsFr   `json:"parametres"`
}

func (a *spawnAction) UnmarshalJSON(data []byte) error {
	type rawAction spawnAction
	return unmarshalObjectOrAbsent(data, (*rawAction)(a), &a.absent)
}

type spawnParameters struct {
	absent       bool
	Tool         laxString `json:"tool"`
	AccountLabel laxString `json:"account_label"`
	Provider     laxString `json:"provider"`
	Model        laxString `json:"model"`
}

func (p *spawnParameters) UnmarshalJSON(data []byte) error {
	type rawParams spawnParameters
	return unmarshalObjectOrAbsent(data, (*rawParams)(p), &p.absent)
}

type spawnParamsFr struct {
	absent bool
	Tool   laxString `json:"outil"`
}

func (p *spawnParamsFr) UnmarshalJSON(data []byte) error {
	type rawParams spawnParamsFr
	return unmarshalObjectOrAbsent(data, (*rawParams)(p), &p.absent)
}

type levelFallbackInfo struct {
	absent bool
	Line   laxString `json:"line"`
}

func (l *levelFallbackInfo) UnmarshalJSON(data []byte) error {
	type rawFB levelFallbackInfo
	return unmarshalObjectOrAbsent(data, (*rawFB)(l), &l.absent)
}

type handoffResponse struct {
	Handoff *handoffInfo `json:"handoff"`
	Line    laxString    `json:"line"`
}

type handoffInfo struct {
	absent bool
	ID     strictInt `json:"id"`
	State  laxString `json:"state"`
	Reason laxString `json:"reason"`
}

func (h *handoffInfo) UnmarshalJSON(data []byte) error {
	type rawHandoff handoffInfo
	return unmarshalObjectOrAbsent(data, (*rawHandoff)(h), &h.absent)
}
