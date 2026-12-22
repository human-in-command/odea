package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

type handleReply struct {
	V      int      `json:"v"`
	Code   int      `json:"code"`
	Output string   `json:"output"`
	Notes  []string `json:"notes"`
}

type pingReply struct {
	V         int      `json:"v"`
	Code      int      `json:"code"`
	Output    string   `json:"output"`
	Notes     []string `json:"notes"`
	Connector string   `json:"connector"`
	Version   string   `json:"version,omitempty"`
	Signals   []string `json:"signals"`
}

func encodeHandleJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func (sv *Service) repBytes(code int, output string, notes []string) []byte {
	n := notes
	if n == nil {
		n = []string{}
	}
	b, err := encodeHandleJSON(handleReply{V: sv.Grammar.Protocol, Code: code, Output: output, Notes: n})
	if err != nil {
		return nil
	}
	return b
}

func (sv *Service) handlePing() []byte {
	sig := append([]string{}, sortedList(sv.Signals)...)
	b, err := encodeHandleJSON(pingReply{
		V:         sv.Grammar.Protocol,
		Code:      grammar.OK,
		Output:    "pong",
		Notes:     []string{},
		Connector: Version,
		Version:   sv.BinaryVersion,
		Signals:   sig,
	})
	if err != nil {
		return nil
	}
	return b
}

func formatHandleVersion(raw json.RawMessage) string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return "None"
	}
	if bytes.Equal(b, []byte("true")) {
		return "True"
	}
	if bytes.Equal(b, []byte("false")) {
		return "False"
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return "'" + strings.ReplaceAll(s, "'", "\\'") + "'"
		}
	}
	return string(b)
}

type signalExtraField struct {
	key string
	val json.RawMessage
}

type signalBaseReply struct {
	V      int             `json:"v"`
	Code   int             `json:"code"`
	Output string          `json:"output"`
	Notes  json.RawMessage `json:"notes"`
}

func (sv *Service) signal(name string, f Signal, sig json.RawMessage, pid int, aPID bool) (out []byte, code int) {
	defer func() {
		if r := recover(); r != nil {
			sv.journal(fmt.Sprintf("signal %s: error %T", name, r))
			out = sv.repBytes(grammar.REFUSAL, fmt.Sprintf("refusal connector_error: %T in the signal \"%s\"", r, name), nil)
			code = grammar.REFUSAL
		}
	}()
	raw, err := f(sig, pid, aPID)
	if err != nil {
		sv.journal(fmt.Sprintf("signal %s: error %s", name, typeLabel(err)))
		return sv.repBytes(grammar.REFUSAL, "refusal connector_error: "+typeLabel(err)+" in the signal \""+name+"\"", nil), grammar.REFUSAL
	}
	return sv.mergeSignalReply(raw)
}

type parsedSignalReply struct {
	code   int
	output string
	notes  json.RawMessage
	extras []signalExtraField
}

func (sv *Service) mergeSignalReply(raw []byte) ([]byte, int) {
	parsed, ok := parseSignalReplyObject(raw)
	if !ok {
		return sv.repBytes(grammar.REFUSAL, "", nil), grammar.REFUSAL
	}
	base, err := sv.encodeSignalBase(parsed.code, parsed.output, parsed.notes)
	if err != nil {
		return sv.repBytes(grammar.REFUSAL, "refusal connector_error: "+typeLabel(err), nil), grammar.REFUSAL
	}
	if len(parsed.extras) == 0 || len(base) < 2 {
		return base, parsed.code
	}
	return appendExtraSignalFields(base, parsed.extras), parsed.code
}

func parseSignalReplyObject(raw []byte) (parsedSignalReply, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return parsedSignalReply{}, false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return parsedSignalReply{}, false
	}
	out := parsedSignalReply{code: grammar.REFUSAL}
	extraIdx := map[string]int{}
	for dec.More() {
		ktok, err := dec.Token()
		key, ok := ktok.(string)
		if err != nil || !ok {
			return parsedSignalReply{}, false
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return parsedSignalReply{}, false
		}
		out.applyField(key, val, extraIdx)
	}
	return out, true
}

func (p *parsedSignalReply) applyField(key string, val json.RawMessage, extraIdx map[string]int) {
	switch key {
	case "code":
		p.code = grammar.REFUSAL
		if n, ok := signalCodeInt(val); ok {
			p.code = n
		}
	case "output":
		p.output = formatSignalOutput(val)
	case "notes":
		p.notes = val
	default:
		if idx, seen := extraIdx[key]; seen {
			p.extras[idx].val = val
			return
		}
		extraIdx[key] = len(p.extras)
		p.extras = append(p.extras, signalExtraField{key: key, val: val})
	}
}

func (sv *Service) encodeSignalBase(code int, output string, notesRaw json.RawMessage) ([]byte, error) {
	if len(notesRaw) == 0 {
		return sv.repBytes(code, output, nil), nil
	}
	var notesBuf bytes.Buffer
	if json.Compact(&notesBuf, notesRaw) != nil {
		notesBuf.Write(bytes.TrimSpace(notesRaw))
	}
	return encodeHandleJSON(signalBaseReply{
		V:      sv.Grammar.Protocol,
		Code:   code,
		Output: output,
		Notes:  notesBuf.Bytes(),
	})
}

func appendExtraSignalFields(base []byte, extras []signalExtraField) []byte {
	var buf bytes.Buffer
	buf.Write(base[:len(base)-1])
	for _, field := range extras {
		k, err := encodeHandleJSON(field.key)
		if err != nil {
			continue
		}
		buf.WriteByte(',')
		buf.Write(k)
		buf.WriteByte(':')
		if json.Compact(&buf, field.val) != nil {
			buf.Write(bytes.TrimSpace(field.val))
		}
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func signalCodeInt(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "true" || s == "false" || s[0] == '"' || s[0] == '{' || s[0] == '[' || strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func formatSignalOutput(raw json.RawMessage) string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return "None"
	}
	if bytes.Equal(b, []byte("true")) {
		return "True"
	}
	if bytes.Equal(b, []byte("false")) {
		return "False"
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			return s
		}
	}
	return string(b)
}

func pidText(pid int, aPID bool) string {
	if !aPID {
		return "None"
	}
	return fmt.Sprint(pid)
}

func usageLine(err error) string {
	var had *grammar.UsageError
	if errors.As(err, &had) {
		return had.Line()
	}
	return "usage: " + err.Error() + " → odea help"
}

func sortedList(m map[string]Signal) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// localMetricOf: when the Odea server has not yet received the first
// periodic reading of a freshly started session, queries the machine's local
// adapter directly (`contract.ReadsContext`) to serve its share of context
// right away if it already exists, or to say that it is only waiting for the
// first step (`canMeasure = true`).
func (sv *Service) localMetricOf(ident *local.Identification) (bool, apiv3.SessionMetricsView) {
	if ident == nil || ident.AgentType == "" {
		return false, nil
	}
	var tool contract.Tool
	for _, o := range sv.Tools {
		if o.Name() == ident.AgentType {
			tool = o
			break
		}
	}
	lc, ok := tool.(contract.ReadsContext)
	if !ok {
		return false, nil
	}
	line, err := sv.sessionLine(ident.SessionID)
	if err != nil || line == nil {
		return true, nil
	}
	sl := localSessionOf(tool, ident, line)
	if sl == nil {
		return false, nil
	}
	if lc.ReadContextCondition(sl) != "" {
		return false, nil
	}
	cx, err := lc.ReadContext(sl)
	if err != nil {
		reason := err.Error()
		return true, apiv3.SessionMetricsFailed{State: contract.FailureState, Reason: &reason}
	}
	if cx == nil {
		return true, nil
	}
	if cx.State == contract.FailureState {
		reason := cx.Reason
		return true, apiv3.SessionMetricsFailed{State: contract.FailureState, Reason: &reason}
	}
	if cx.Used <= 0 {
		return true, nil
	}
	return true, contextMetricWithCatalog(tool, cx, sl, math.MaxInt, sv.Catalog)
}

// sessionLine: the line of the session in the list served to this machine, re-read
// once if it is not in the cached list. Nil when the session is unknown.
func (sv *Service) sessionLine(sessionID int64) (*local.SessionEntry, error) {
	sessions, err := sv.Sessions(FreshSessionsS)
	if err != nil {
		return nil, err
	}
	if line := lineOfSession(sessions, sessionID); line != nil {
		return line, nil
	}
	if sessions, err = sv.Sessions(SessionsRereadS); err == nil {
		return lineOfSession(sessions, sessionID), nil
	}
	return nil, nil
}

func lineOfSession(sessions []local.SessionEntry, sessionID int64) *local.SessionEntry {
	for i := range sessions {
		if sessions[i].SessionID == sessionID {
			return &sessions[i]
		}
	}
	return nil
}

// localSessionOf: the tool's local session for the line; nil when it knows none.
func localSessionOf(tool contract.Tool, ident *local.Identification, line *local.SessionEntry) *contract.LocalSession {
	sid := ident.SessionID
	ref := contract.SessionRef{SessionKey: line.SessionKey, AgentType: ident.AgentType, SessionID: &sid}
	if line.HasPID && line.PID >= math.MinInt && line.PID <= math.MaxInt {
		p := int(line.PID)
		ref.PID = &p
	}
	var sl *contract.LocalSession
	var no *contract.No
	if ro, ok := tool.(contract.OpenableRegistry); ok {
		sl, no = ro.LocalSessionWithRegistry(ref, ro.OpenRegistry())
	} else {
		sl, no = tool.LocalSession(ref)
	}
	if no != nil || sl == nil {
		return nil
	}
	return sl
}

// contextMetric: the context reading served for a session whose context fill is known.
func contextMetric(tool contract.Tool, cx *contract.Context, sl *contract.LocalSession) apiv3.SessionMetricsView {
	return contextMetricWithCatalog(tool, cx, sl, math.MaxInt, nil)
}

func contextMetricWithLimit(tool contract.Tool, cx *contract.Context, sl *contract.LocalSession, maxInt int64) apiv3.SessionMetricsView {
	return contextMetricWithCatalog(tool, cx, sl, maxInt, nil)
}

func contextMetricWithCatalog(tool contract.Tool, cx *contract.Context, sl *contract.LocalSession, maxInt int64, cat contract.CatalogReader) apiv3.SessionMetricsView {
	out := apiv3.SessionMetricsMeasured{
		Nature: cx.Nature,
	}
	if cx.Used >= 0 && cx.Used <= math.MaxInt && cx.Used <= maxInt {
		used := int(cx.Used)
		out.ContextUsed = &used
	}
	var model string
	if lm, ok := tool.(contract.ReadsModel); ok && lm.ReadModelCondition(sl) == "" {
		model, _ = lm.ReadModel(sl)
		if model != "" {
			m := model
			out.Model = &m
		}
	}
	window := contextWindowOf(tool, model, cx.Max, cat)
	if window > 0 && window <= math.MaxInt && window <= maxInt {
		maxW := int(window)
		out.ContextMax = &maxW
		if out.ContextUsed != nil && cx.Nature != contract.NatureCumulative {
			rounded := math.Round(float64(cx.Used) * 100.0 / float64(window))
			if rounded >= 0 && rounded < float64(math.MaxInt) && rounded <= float64(maxInt) {
				pct := int(rounded)
				out.Percent = &pct
			}
		}
	}
	return out
}

func contextWindowOf(tool contract.Tool, model string, window int64, cat contract.CatalogReader) int64 {
	if window > 0 || model == "" {
		return window
	}
	if cm, ok := tool.(contract.ModelCatalog); ok {
		for _, mc := range cm.CatalogModels() {
			if mc.ID == model && mc.Window > 0 {
				return int64(mc.Window)
			}
		}
	}
	if cat != nil {
		if w := cat.ContextWindow(model); w > 0 {
			return int64(w)
		}
	}
	return window
}
