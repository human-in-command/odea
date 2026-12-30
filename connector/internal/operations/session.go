// The "my session" operations: whoami, role, presence,
// welcome, context, capabilities, effort, handoff note.
package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// -- my session --

func optStrPtr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func escapedRaw(raw json.RawMessage) json.RawMessage {
	var escaped bytes.Buffer
	json.HTMLEscape(&escaped, raw)
	return escaped.Bytes()
}

type selfRawOutput struct {
	SessionID int64           `json:"session_id"`
	Code      *string         `json:"code"`
	AgentType *string         `json:"agent_type"`
	Source    string          `json:"source"`
	Detail    string          `json:"detail"`
	Metrics   json.RawMessage `json:"mesures"`
	Launched  json.RawMessage `json:"lancees,omitempty"`
}

func metricFieldsOf(m apiv3.SessionMetricsView) (state, reason, nature, model string, used, maxWin, pct, age *int, inTurn *bool, stale, ok bool) {
	switch v := m.(type) {
	case apiv3.SessionMetricsMeasured:
		return v.State, derefStr(v.Reason), v.Nature, derefStr(v.Model), v.ContextUsed, v.ContextMax, v.Percent, v.AgeS, v.InTurn, v.Stale, true
	case *apiv3.SessionMetricsMeasured:
		if v == nil {
			return "", "", "", "", nil, nil, nil, nil, nil, false, false
		}
		return v.State, derefStr(v.Reason), v.Nature, derefStr(v.Model), v.ContextUsed, v.ContextMax, v.Percent, v.AgeS, v.InTurn, v.Stale, true
	case apiv3.SessionMetricsFailed:
		return v.State, derefStr(v.Reason), v.Nature, derefStr(v.Model), v.ContextUsed, v.ContextMax, v.Percent, nil, nil, false, true
	case *apiv3.SessionMetricsFailed:
		if v == nil {
			return "", "", "", "", nil, nil, nil, nil, nil, false, false
		}
		return v.State, derefStr(v.Reason), v.Nature, derefStr(v.Model), v.ContextUsed, v.ContextMax, v.Percent, nil, nil, false, true
	default:
		return "", "", "", "", nil, nil, nil, nil, nil, false, false
	}
}

func metricToRaw(m apiv3.SessionMetricsView) json.RawMessage {
	state, reason, nature, model, used, maxWin, pct, _, _, _, ok := metricFieldsOf(m)
	if !ok {
		return nil
	}
	out := sessionMetricRaw{
		State:  state,
		Reason: reason,
		Nature: nature,
		Model:  model,
	}
	if used != nil {
		u := int64(*used)
		out.ContextUsed = &u
	}
	if maxWin != nil {
		mx := int64(*maxWin)
		out.ContextMax = &mx
	}
	if pct != nil {
		p := int64(*pct)
		out.Percent = &p
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return encoded
}

func (g *Operations) self(_ A, _ *string) (Output, error) {
	i := g.ident
	at := i.AgentType
	if at == "" {
		at = "?"
	}
	var l string
	switch {
	case i.Handle != "" && i.Code != "":
		l = fmt.Sprintf("%s#%s (session #%d, %s)", i.Handle, i.Code, i.SessionID, at)
	case i.Handle != "":
		l = fmt.Sprintf("%s (session #%d, %s)", i.Handle, i.SessionID, at)
	default:
		l = fmt.Sprintf("session #%d", i.SessionID)
		if i.Code != "" {
			l += " \"" + i.Code + "\""
		}
		l += " (" + at + ")"
	}
	l += " — recognized by " + sourceWord(i.Source) + " (" + i.Detail + ")"
	// the share of context of the calling session, read at Odea's — the
	// identity never waits for it (timingMeasure bounds the call). The same
	// response carries its spawned sessions that are still alive.
	self, rawBody, err := g.selfOf()
	var m apiv3.SessionMetricsView
	if self != nil {
		m = self.Metrics
	}
	rawMetrics, _ := rawObjectField(escapedRaw(rawBody), "metrics")
	rawLaunched, _ := rawObjectField(escapedRaw(rawBody), "launched")
	canMeasure := sessionCanMeasureContext(self)
	mesuresRaw := rawMetrics
	if err == nil && !contextMetricPresent(m) && g.localMetric != nil {
		localAllowed, mLocal := g.localMetric()
		if localAllowed {
			canMeasure = true
		}
		if mLocal != nil {
			m = mLocal
			mesuresRaw = metricToRaw(mLocal)
		}
	}
	var launchedList []apiv3.SessionLaunchedItem
	if self != nil {
		launchedList = self.Launched
	}
	raw := selfRawOutput{
		SessionID: i.SessionID,
		Code:      optStrPtr(i.Code),
		AgentType: optStrPtr(i.AgentType),
		Source:    i.Source,
		Detail:    i.Detail,
		Metrics:   mesuresRaw,
	}
	if len(bytes.TrimSpace(rawLaunched)) > 0 {
		raw.Launched = rawLaunched
	}
	return Output{Text: l + "\n" + contextLineFor(m, err, canMeasure) + launchedLinesWithRaw(launchedList, rawLaunched), Raw: raw}, nil
}

// sourceWord: how the session was recognized, as the identity line says
// it. The source keeps its internal name everywhere else.
func sourceWord(source string) string {
	if source == "ascendance" {
		return "ancestry"
	}
	return source
}

func contextMetricPresent(m apiv3.SessionMetricsView) bool {
	state, _, _, _, used, _, _, _, _, _, ok := metricFieldsOf(m)
	if !ok {
		return false
	}
	if state == "failed" {
		return true
	}
	return used != nil
}

func sessionCanMeasureContext(self *apiv3.SessionCapabilitiesResponse) bool {
	if self == nil || self.Capabilities == nil {
		return false
	}
	c, ok := self.Capabilities["odea/session.context.read"]
	return ok && c.State == apiv3.CapabilityAnswerYes
}

func elapsedSecondsFromRFC3339(raw string) (int64, bool) {
	if strings.TrimSpace(raw) == "" {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil {
		return 0, false
	}
	sec := int64(Now().Sub(t).Seconds())
	if sec < 0 {
		sec = 0
	}
	return sec, true
}

// launchedLinesWithRaw: the sessions this one (or the lineage it succeeds)
// spawned and that are still alive — action number, role, code, thread, since
// when, last activity; the command to terminate them. Nothing when there are
// none: `odea whoami` stays short.
func launchedLinesWithRaw(launchedList []apiv3.SessionLaunchedItem, rawLaunched json.RawMessage) string {
	if len(launchedList) == 0 {
		return ""
	}
	rawItems := rawJSONObjects(rawLaunched)
	var b strings.Builder
	fmt.Fprintf(&b, "\nsessions spawned, still alive (%d) — to terminate when their lot is delivered"+
		": odea terminate --action <n>", len(launchedList))
	for idx, o := range launchedList {
		var rawItem json.RawMessage
		if idx < len(rawItems) {
			rawItem = rawItems[idx]
		}
		l := "\n  #" + strconv.FormatInt(o.ActionID, 10)
		if o.Role != nil {
			l += " \"" + OneLine(*o.Role, 60) + "\""
		}
		if c := derefStr(o.Code); c != "" {
			l += " (#" + c + ")"
		}
		if o.Thread != nil {
			l += " · thread " + strconv.FormatInt(o.Thread.ID, 10)
		}
		if d, ok := rawIntField(rawItem, "depuis_s"); ok {
			l += " · spawned " + ago(d)
		} else if d, ok := elapsedSecondsFromRFC3339(o.Since); ok {
			l += " · spawned " + ago(d)
		}
		declared := o.Declared
		if !declared {
			if legacyDec, ok := rawBoolField(rawItem, "declaree"); ok && legacyDec {
				declared = true
			}
		}
		if !declared {
			l += " · not declared yet"
		} else if a, ok := rawIntField(rawItem, "activite_s"); ok {
			l += " · active " + ago(a)
		} else if a, ok := elapsedSecondsFromRFC3339(o.LastActivity); ok {
			l += " · active " + ago(a)
		}
		b.WriteString(l)
	}
	return b.String()
}

// ago: "just now", "12 min ago", "1 h 05 ago", "3 d ago" (beyond two
// days, hours no longer help).
func ago(sec int64) string {
	switch {
	case sec < 60:
		return "just now"
	case sec >= 48*3600:
		return fmt.Sprintf("%d d ago", sec/86400)
	}
	return HumanDuration(sec) + " ago"
}

// timingMeasure: the maximum wait for the share of context in `odea moi` —
// its identity line never waits for it (2-3 s at most). A variable for
// tests.
var timingMeasure = 2500 * time.Millisecond

// errMeasureTimeout: the measurement did not come in time (the call goes on in
// the background, its response is lost).
var errMeasureTimeout = errors.New("measurement not received in time")

// selfOf: what Odea knows of ITS session (GET /api/v3/sessions/{id}/capabilities,
// the route of `odea context`) — its `metrics` view, its `launched` —
// without ever waiting more than timingMeasure. A nil object: Odea did not
// answer (err), or nothing to read.
func (g *Operations) selfOf() (*apiv3.SessionCapabilitiesResponse, json.RawMessage, error) {
	type rep struct {
		m   *apiv3.SessionCapabilitiesResponse
		raw json.RawMessage
		err error
	}
	c := make(chan rep, 1)
	go func() {
		var resp apiv3.SessionCapabilitiesResponse
		raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/capabilities", g.sid), &resp)
		if err != nil {
			c <- rep{err: err}
			return
		}
		c <- rep{m: &resp, raw: raw}
	}()
	select {
	case r := <-c:
		return r.m, r.raw, r.err
	case <-time.After(timingMeasure):
		return nil, nil, errMeasureTimeout
	}
}

// contextLine: the share of context of the calling session, in one line —
// "context: 43% (430 k / 1 M)", its age when the value is more than a few
// minutes old; without a measurement, "no measurement (the tool does not
// give it)". The contract held: a cumulative total is never compared to a
// window, a failure says its reason. `err`: Odea did not answer (or not in
// time) — said, never silent.
func contextLine(m apiv3.SessionMetricsView, err error) string {
	return contextLineFor(m, err, false)
}

func contextLineFor(m apiv3.SessionMetricsView, err error, canMeasure bool) string {
	if err != nil {
		return "context: unknown (Odea did not answer)"
	}
	withoutMetric := "context: no measurement (the tool does not give it)"
	if canMeasure {
		withoutMetric = "context: not measured yet (first reading pending)"
	}
	state, reason, nature, _, used, maxWin, pct, age, _, _, ok := metricFieldsOf(m)
	if !ok {
		return withoutMetric
	}
	if state == "failed" {
		if reason == "" {
			reason = "unknown reason"
		}
		return "context: measurement failed (" +
			OneLine(reason, 80) + ")" + metricAge(age)
	}
	if used == nil {
		return withoutMetric
	}
	u := int64(*used)
	var l string
	switch {
	case nature == "cumulative":
		l = "context: " + CompactSize(u) + " (cumulative)"
	case pct != nil:
		l = "context: " + strconv.Itoa(*pct) + "%"
		if maxWin != nil {
			l += " (" + CompactSize(u) + " / " + CompactSize(int64(*maxWin)) + ")"
		}
	case maxWin != nil:
		l = "context: " + CompactSize(u) + " / " + CompactSize(int64(*maxWin))
	default:
		l = "context: " + CompactSize(u) + " (window unknown)"
	}
	return l + metricAge(age)
}

// metricAge: the age of the value when it is more than a few minutes old —
// "· measured 12 min ago"; a fresh value does not say it.
func metricAge(age *int) string {
	if age == nil || *age < 300 {
		return ""
	}
	return " · measured " + HumanDuration(int64(*age)) + " ago"
}

func (g *Operations) settle(body any, dst any) (json.RawMessage, error) {
	return g.sendRuntime("PATCH", fmt.Sprintf("/api/v3/sessions/%d", g.sid), body, dst)
}

func (g *Operations) role(a A, _ *string) (Output, error) {
	if a.Bool("clear") == a.Bool("role") {
		return Output{}, usage("give a role, or --clear", `odea role "<role>"`)
	}
	var roleValue *string
	if !a.Bool("clear") {
		roleText := a.String("role")
		roleValue = &roleText
	}
	body := struct {
		Role *string `json:"role"`
	}{Role: roleValue}
	var resp apiv3.Session
	raw, err := g.settle(body, &resp)
	if err != nil {
		return Output{}, err
	}
	if a.Bool("clear") {
		return Output{Text: "ok role cleared", Raw: raw}, nil
	}
	roleName := resp.Role
	if roleName == "" {
		roleName = a.String("role")
	}
	return Output{Text: "ok role \"" + roleName + "\"", Raw: raw}, nil
}

func (g *Operations) presence(a A, _ *string) (Output, error) {
	if a.String("state") == "clear" {
		if a.Bool("note") {
			return Output{}, usage("--note with clear", "odea presence clear")
		}
		raw, err := g.settle(struct {
			Presence *string `json:"presence"`
		}{Presence: nil}, nil)
		if err != nil {
			return Output{}, err
		}
		return Output{Text: "ok presence cleared", Raw: raw}, nil
	}
	body := struct {
		Presence     string  `json:"presence"`
		PresenceNote *string `json:"presence_note,omitempty"`
	}{Presence: a.String("state")}
	if a.Bool("note") {
		noteText := a.String("note")
		body.PresenceNote = &noteText
	}
	raw, err := g.settle(body, nil)
	if err != nil {
		return Output{}, err
	}
	t := "ok presence: " + a.String("state")
	if a.Bool("note") {
		t += " (" + a.String("note") + ")"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) sheet(a A, _ *string) (Output, error) {
	if a.Bool("served") {
		if a.Bool("full") {
			return Output{}, usage("--served and --full exclude each other",
				"odea welcome --served  or  odea welcome --full")
		}
		return g.servedSheet()
	}
	params := []Param{{"format", "json"}, {"access", "command"}}
	if !a.Bool("full") {
		params = append(params, Param{"short", "true"})
	}
	var resp apiv3.SessionWelcomeResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/welcome", g.sid)+Q(params...), &resp)
	if err != nil {
		return Output{}, err
	}
	text := strings.TrimRight(resp.Text, "\n")
	if text == "" {
		if fb := rawStringField(raw, "text"); fb != "" {
			text = strings.TrimRight(fb, "\n")
		}
	}
	// the wake-up line comes from the connector, which knows whether it
	// delivers to the session (the server no longer says it) — added like
	// the hook.
	if g.wakeupLines != nil {
		if l := g.wakeupLines(); len(l) > 0 {
			text += "\n" + strings.Join(l, "\n")
		}
	}
	return Output{Text: text, Raw: raw}, nil
}

// servedSheet: the welcome sheet as the tool received it, byte for byte (the
// text the connector served and pushed to Odea), then a line: when, by
// which tool, its size against the tool's cap.
func (g *Operations) servedSheet() (Output, error) {
	var r apiv3.SessionServedWelcomeResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/served-welcome", g.sid), &r)
	if err != nil {
		return Output{}, err
	}
	ceiling := "cap unknown"
	if r.MaxCharacters > 0 {
		ceiling = fmt.Sprintf("cap %d", r.MaxCharacters)
	}
	chars := ""
	if _, hasChars := rawObjectField(raw, "characters"); hasChars {
		chars = strconv.Itoa(r.Characters)
	}
	line := fmt.Sprintf("served at %s by %s: %s char. / %s", g.hm(r.ServedAt), r.Tool,
		chars, ceiling)
	if r.Short {
		line += " — short sheet, for lack of room (odea welcome --full)"
	}
	return Output{Text: r.Body + "\n" + line, Raw: raw}, nil
}
