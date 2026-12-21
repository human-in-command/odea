// The "my session" operations: whoami, role, presence,
// welcome, context, capabilities, effort, handoff note.
package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

type selfRawOutput struct {
	SessionID int64           `json:"session_id"`
	Code      *string         `json:"code"`
	AgentType *string         `json:"agent_type"`
	Source    string          `json:"source"`
	Detail    string          `json:"detail"`
	Metrics   any             `json:"mesures"`
	Launched  json.RawMessage `json:"lancees,omitempty"`
}

func metricToRaw(m *sessionMetric) any {
	if m == nil || m.absent {
		return nil
	}
	out := sessionMetricRaw{
		State:  m.State.String(),
		Reason: m.Reason.String(),
		Nature: m.Nature.String(),
		Model:  m.Model.String(),
	}
	if u, ok := m.ContextUsed.Int64(); ok {
		out.ContextUsed = &u
	}
	if mx, ok := m.ContextMax.Int64(); ok {
		out.ContextMax = &mx
	}
	if m.Percent != nil {
		if p, ok := m.Percent.Float64(); ok {
			v := int64(p)
			out.Percent = &v
		}
	}
	return out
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
	self, rawMetrics, err := g.selfOf()
	var m *sessionMetric
	if self != nil {
		m = self.Metrics
		if m != nil && m.absent {
			m = nil
		}
	}
	canMeasure := sessionCanMeasureContext(self)
	var mesuresRaw any = rawMetrics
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
	var launchedList laxSlice[launchedSessionInfo]
	if self != nil && len(bytes.TrimSpace(self.Launched)) > 0 {
		_ = json.Unmarshal(self.Launched, &launchedList)
	}
	raw := selfRawOutput{
		SessionID: i.SessionID,
		Code:      optStrPtr(i.Code),
		AgentType: optStrPtr(i.AgentType),
		Source:    i.Source,
		Detail:    i.Detail,
		Metrics:   mesuresRaw,
	}
	if self != nil && len(bytes.TrimSpace(self.Launched)) > 0 {
		raw.Launched = self.Launched
	}
	return Output{Text: l + "\n" + contextLineFor(m, err, canMeasure) + launchedLines(launchedList), Raw: raw}, nil
}

// sourceWord: how the session was recognized, as the identity line says
// it. The source keeps its internal name everywhere else.
func sourceWord(source string) string {
	if source == "ascendance" {
		return "ancestry"
	}
	return source
}

func contextMetricPresent(m *sessionMetric) bool {
	if m == nil || m.absent {
		return false
	}
	if m.State.String() == "failed" {
		return true
	}
	_, ok := m.ContextUsed.Int64()
	return ok
}

func sessionCanMeasureContext(self *sessionCapabilitiesResponse) bool {
	if self == nil || self.Capabilities == nil {
		return false
	}
	c := self.Capabilities.byKey["odea/session.context.read"]
	return c != nil && !c.absent && c.State.String() == "yes"
}

// launchedLines: the sessions this one (or the lineage it succeeds) spawned
// and that are still alive — action number, role, code, thread, since when,
// last activity; the command to terminate them. Nothing when there are none:
// `odea moi` stays short.
func launchedLines(launchedList []launchedSessionInfo) string {
	if len(launchedList) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\nsessions spawned, still alive (%d) — to terminate when their lot is delivered"+
		": odea terminate --action <n>", len(launchedList))
	for _, o := range launchedList {
		l := "\n  #" + o.ActionID.String()
		if hasRawValue(o.Role) {
			var rStr laxString
			if json.Unmarshal(o.Role, &rStr) == nil {
				l += " \"" + OneLine(rStr.String(), 60) + "\""
			}
		}
		if c := o.Code.String(); c != "" {
			l += " (#" + c + ")"
		}
		if o.Thread != nil && !o.Thread.absent {
			l += " · thread " + o.Thread.ID.String()
		}
		if d, ok := o.SinceS.Int64(); ok {
			l += " · spawned " + ago(d)
		}
		if !o.Declared {
			l += " · not declared yet"
		} else if a, ok := o.ActivityS.Int64(); ok {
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
// the route of `odea contexte`) — its `mesures` view, its `lancees` —
// without ever waiting more than timingMeasure. A nil object: Odea did not
// answer (err), or nothing to read.
func (g *Operations) selfOf() (*sessionCapabilitiesResponse, json.RawMessage, error) {
	type rep struct {
		m   *sessionCapabilitiesResponse
		raw json.RawMessage
		err error
	}
	c := make(chan rep, 1)
	go func() {
		var resp sessionCapabilitiesResponse
		raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/capabilities", g.sid), &resp)
		if err != nil {
			c <- rep{err: err}
			return
		}
		var wrapper struct {
			Metrics json.RawMessage `json:"metrics"`
		}
		_ = decodeRawJSON(raw, &wrapper)
		c <- rep{m: &resp, raw: wrapper.Metrics}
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
func contextLine(m *sessionMetric, err error) string {
	return contextLineFor(m, err, false)
}

func contextLineFor(m *sessionMetric, err error, canMeasure bool) string {
	if err != nil {
		return "context: unknown (Odea did not answer)"
	}
	withoutMetric := "context: no measurement (the tool does not give it)"
	if canMeasure {
		withoutMetric = "context: not measured yet (first reading pending)"
	}
	if m == nil || m.absent {
		return withoutMetric
	}
	if m.State.String() == "failed" {
		reason := m.Reason.String()
		if reason == "" {
			reason = "unknown reason"
		}
		return "context: measurement failed (" +
			OneLine(reason, 80) + ")" + metricAge(m)
	}
	u, ok := m.ContextUsed.Int64()
	if !ok {
		return withoutMetric
	}
	var l string
	mx, mxOk := m.ContextMax.Int64()
	switch {
	case m.Nature.String() == "cumulative":
		l = "context: " + CompactSize(u) + " (cumulative)"
	case m.Percent != nil:
		if p, ok := m.Percent.Float64(); ok {
			l = "context: " + fmt.Sprintf("%.0f", p) + "%"
		} else {
			l = "context: %"
		}
		if mxOk {
			l += " (" + CompactSize(u) + " / " + CompactSize(mx) + ")"
		}
	case mxOk:
		l = "context: " + CompactSize(u) + " / " + CompactSize(mx)
	default:
		l = "context: " + CompactSize(u) + " (window unknown)"
	}
	return l + metricAge(m)
}

// metricAge: the age of the value when it is more than a few minutes old —
// "· measured 12 min ago"; a fresh value does not say it.
func metricAge(m *sessionMetric) string {
	a, ok := m.AgeS.Int64()
	if !ok || a < 300 {
		return ""
	}
	return " · measured " + HumanDuration(a) + " ago"
}

func (g *Operations) settle(body any, dst any) (any, error) {
	return g.sendRuntime("PATCH", fmt.Sprintf("/api/v3/sessions/%d", g.sid), body, dst)
}

func (g *Operations) role(a A, _ *string) (Output, error) {
	if a.Bool("clear") == a.Bool("role") {
		return Output{}, usage("give a role, or --clear", `odea role "<role>"`)
	}
	body := struct {
		Role any `json:"role"`
	}{Role: a.Any("role")}
	if a.Bool("clear") {
		body.Role = nil
	}
	var resp sessionPatchResponse
	raw, err := g.settle(body, &resp)
	if err != nil {
		return Output{}, err
	}
	if a.Bool("clear") {
		return Output{Text: "ok role cleared", Raw: raw}, nil
	}
	roleName := resp.Role.String()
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
			Presence any `json:"presence"`
		}{Presence: nil}, nil)
		if err != nil {
			return Output{}, err
		}
		return Output{Text: "ok presence cleared", Raw: raw}, nil
	}
	body := struct {
		Presence     any `json:"presence"`
		PresenceNote any `json:"presence_note,omitempty"`
	}{Presence: a.Any("state")}
	if a.Bool("note") {
		body.PresenceNote = a.Any("note")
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
	var short any = "true"
	if a.Bool("full") {
		short = nil
	}
	var resp apiv3.SessionWelcomeResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/welcome", g.sid)+
		Q(Param{"format", "json"}, Param{"access", "command"}, Param{"short", short}), &resp)
	if err != nil {
		return Output{}, err
	}
	text := strings.TrimRight(resp.Text, "\n")
	if text == "" {
		var fb struct {
			Text laxString `json:"text"`
		}
		if decodeRawJSON(raw, &fb) == nil && fb.Text.String() != "" {
			text = strings.TrimRight(fb.Text.String(), "\n")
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
	var r servedWelcomeResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/served-welcome", g.sid), &r)
	if err != nil {
		return Output{}, err
	}
	ceiling := "cap unknown"
	if p, ok := r.MaxCharacters.Int64(); ok && p > 0 {
		ceiling = fmt.Sprintf("cap %d", p)
	}
	line := fmt.Sprintf("served at %s by %s: %s char. / %s", HM(r.ServedAt.String()), r.Tool.String(),
		r.Characters.String(), ceiling)
	if r.Short {
		line += " — short sheet, for lack of room (odea welcome --full)"
	}
	return Output{Text: r.Body.String() + "\n" + line, Raw: raw}, nil
}
