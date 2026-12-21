package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func (g *Operations) context(_ A, _ *string) (Output, error) {
	var r sessionCapabilitiesResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/capabilities", g.sid), &r)
	if err != nil {
		return Output{}, err
	}
	// under the measurement, what the session knows about itself besides —
	// its tokens and its account's quota. An older server does not serve
	// `effort`: nothing is said about it.
	var effort *sessionEffort
	hasEffort := len(bytes.TrimSpace(r.Effort)) > 0
	if hasEffort && !bytes.Equal(bytes.TrimSpace(r.Effort), []byte("null")) {
		var ef sessionEffort
		if json.Unmarshal(r.Effort, &ef) == nil && !ef.absent {
			effort = &ef
		}
	}
	lines := []string{metricLine(r.Metrics, effort, hasEffort)}
	for _, l := range []string{tokensLine(r.Usage), quotaLine(r.Quota)} {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return Output{Text: strings.Join(lines, "\n"), Raw: raw}, nil
}

// effortLine: the level served or requested at spawn; without it, the
// tool's default (which Odea does not know).
func effortLine(e *sessionEffort) string {
	if e == nil || e.absent {
		return "effort: the tool's default"
	}
	if e.Source.String() == "launch" {
		return "effort " + e.Level.String() + " (asked at spawn)"
	}
	return "effort " + e.Level.String()
}

// metricLine: model, effort, context, turn, age of the measurement.
func metricLine(m *sessionMetric, effort *sessionEffort, said bool) string {
	e := ""
	if said {
		e = effortLine(effort)
	}
	if m == nil || m.absent {
		l := "no measurement for this session (the connector has not measured it yet)"
		if e != "" {
			l += " · " + e
		}
		return l
	}
	model := m.Model.String()
	if model == "" {
		model = "unknown model"
	}
	bits := []string{model, e}
	if u, ok := m.ContextUsed.Int64(); ok {
		c := "context " + formatThousands(u)
		if mx, ok := m.ContextMax.Int64(); ok && mx != 0 {
			c += " / " + formatThousands(mx)
		}
		if m.Percent != nil {
			c += percentText(m.Percent)
		}
		bits = append(bits, c)
	}
	if m.InTurn != nil {
		if *m.InTurn {
			bits = append(bits, "in a turn")
		} else {
			bits = append(bits, "at rest")
		}
	}
	if age, ok := m.AgeS.Int64(); ok {
		bits = append(bits, "measured "+fmt.Sprintf("%d", age)+" s ago")
	}
	if m.Stale {
		bits = append(bits, "stale")
	}
	var guard []string
	for _, b := range bits {
		if b != "" {
			guard = append(guard, b)
		}
	}
	return strings.Join(guard, " · ")
}

// percentText: the percentage suffix for the context line, printed as an
// integer when whole, with its decimal otherwise (the old pyjson s(…) behavior).
func percentText(p *laxFloat) string {
	v, ok := p.Float64()
	if !ok {
		return ""
	}
	if v == float64(int64(v)) {
		return fmt.Sprintf(" (%d%%)", int64(v))
	}
	return fmt.Sprintf(" (%s%%)", strconv.FormatFloat(v, 'f', -1, 64))
}

// tokensLine: the session's tokens since its start.
func tokensLine(c *sessionUsage) string {
	if c == nil || c.absent {
		return ""
	}
	fields := []struct {
		val   strictInt
		label string
	}{
		{c.Input, "input"},
		{c.Output, "output"},
		{c.CacheRead, "cache read"},
		{c.CacheWrite, "cache write"},
		{c.Requests, "requests"},
	}
	var bits []string
	for _, f := range fields {
		if v, ok := f.val.Int64(); ok {
			bits = append(bits, formatThousands(v)+" "+f.label)
		}
	}
	if len(bits) == 0 {
		return ""
	}
	return "tokens since the start: " + strings.Join(bits, " · ") + " (read at " + HM(c.At.String()) + ")"
}

// quotaLine: the windows of the account that serves the session.
func quotaLine(q *sessionQuota) string {
	if q == nil || q.absent {
		return ""
	}
	var bits []string
	for _, o := range q.Windows {
		b := o.Window.String() + " "
		n, ok := o.Utilization.Float64()
		switch {
		case !ok:
			b += "?"
		case o.Unit.String() == "amount":
			b += formatPyFloat(n)
		default:
			b += fmt.Sprintf("%.0f%%", n)
		}
		if o.ResetsAt.String() != "" {
			b += " (reset " + HM(o.ResetsAt.String()) + ")"
		}
		bits = append(bits, b)
	}
	if len(bits) == 0 {
		return "quota " + q.ToolAccount.String() + ": no measurement"
	}
	return "quota " + q.ToolAccount.String() + ": " + strings.Join(bits, " · ")
}

func (g *Operations) capabilities(a A, _ *string) (Output, error) {
	sid := fmt.Sprint(g.sid)
	if a.Any("session") != nil {
		sid = a.String("session")
	}
	var r sessionCapabilitiesResponse
	raw, err := g.getRuntime("/api/v3/sessions/"+sid+"/capabilities", &r)
	if err != nil {
		return Output{}, err
	}
	var yes, no []string
	if r.Capabilities != nil {
		for _, kv := range r.Capabilities.entries {
			if kv.Val == nil || kv.Val.absent {
				continue
			}
			if kv.Val.State.String() == "yes" {
				yes = append(yes, kv.Key)
			} else {
				no = append(no, kv.Key)
			}
		}
	}
	l := fmt.Sprintf("session %s: %d yes, %d no", sid, len(yes), len(no))
	if r.Source.String() == "" {
		l += " (nothing declared by a connector)"
	}
	lines := []string{l}
	for _, k := range no {
		v := r.Capabilities.byKey[k]
		lines = append(lines, "no "+k+": "+OneLine(v.Reason.String(), 200))
	}
	if a.Bool("all") {
		for _, k := range yes {
			x := "yes " + k
			if via := r.Capabilities.byKey[k].Via.String(); via != "" {
				x += " : " + OneLine(via, 120)
			}
			lines = append(lines, x)
		}
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// effort: `odea effort <level>` changes the reasoning effort of ITS
// session, taken at the next turn (on the server side: an action goes to the
// machine, the thread line says the change). The server's family refusal
// (claude-code sets it at spawn, cursor ties it to the model) comes back as
// is: the api.Refusal is made readable by AgoraRefusal.
func (g *Operations) effort(a A, _ *string) (Output, error) {
	var r effortResponse
	raw, err := g.sendRuntime("POST", fmt.Sprintf("/api/v3/sessions/%d/effort", g.sid),
		struct {
			Reasoning any `json:"reasoning"`
		}{Reasoning: a.Any("level")}, &r)
	if err != nil {
		return Output{}, err
	}
	id := "?"
	if len(bytes.TrimSpace(r.ID)) > 0 {
		var idStr laxString
		if json.Unmarshal(r.ID, &idStr) == nil {
			id = idStr.String()
		}
	}
	state := r.State.String()
	if state == "" {
		state = "requested"
	}
	return Output{Text: "ok switches to the effort " + a.String("level") + " at the next turn (action " +
		id + ", " + state + ")", Raw: raw}, nil
}

// HandoffNoteLine: the output of `odea handoff-note` — the successor spawned,
// or the abandonment of the handoff (the handoff note is kept, the session
// stays in place).
func HandoffNoteLine(r *handoffResponse) string {
	var id, state, reason string
	if r != nil && r.Handoff != nil && !r.Handoff.absent {
		id = r.Handoff.ID.String()
		state = r.Handoff.State.String()
		reason = r.Handoff.Reason.String()
	}
	if state == "abandoned" {
		if reason == "" {
			reason = "?"
		}
		return "handoff note kept, but relay #" + id + " abandoned: " +
			reason + " — you stay in place, go on with your work"
	}
	line := ""
	if r != nil {
		line = r.Line.String()
	}
	return "ok handoff note deposited (relay #" + id + ") · " + line
}

func (g *Operations) handoffNote(_ A, text *string) (Output, error) {
	var r handoffResponse
	raw, err := g.sendRuntime("POST", fmt.Sprintf("/api/v3/sessions/%d/handoff-note", g.sid),
		struct {
			Note any `json:"note"`
		}{Note: textOf(text)}, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: HandoffNoteLine(&r), Raw: raw}, nil
}
