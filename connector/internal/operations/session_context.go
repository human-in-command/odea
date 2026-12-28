package operations

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

func (g *Operations) context(_ A, _ *string) (Output, error) {
	var r apiv3.SessionCapabilitiesResponse
	raw, err := g.getRuntime(fmt.Sprintf("/api/v3/sessions/%d/capabilities", g.sid), &r)
	if err != nil {
		return Output{}, err
	}
	// under the measurement, what the session knows about itself besides —
	// its tokens and its account's quota. An older server does not serve
	// `effort`: nothing is said about it.
	_, hasEffort := rawObjectField(rawBytesOf(raw), "effort")
	rawPct, hasRawPct := rawFloatField(rawBytesOf(raw), "metrics", "percent")
	rawUsage, _ := rawObjectField(rawBytesOf(raw), "usage")
	lines := []string{metricLineWithPercent(r.Metrics, r.Effort, hasEffort, rawPct, hasRawPct)}
	loc := g.tzLocation()
	for _, l := range []string{tokensLineWithRaw(r.Usage, rawUsage, loc), quotaLine(r.Quota, loc)} {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return Output{Text: strings.Join(lines, "\n"), Raw: raw}, nil
}

// effortLine: the level served or requested at spawn; without it, the
// tool's default (which Odea does not know).
func effortLine(e *apiv3.SessionEffortSummary) string {
	if e == nil {
		return "effort: the tool's default"
	}
	if e.Source == "launch" {
		return "effort " + e.Level + " (asked at spawn)"
	}
	return "effort " + e.Level
}

// metricLine: model, effort, context, turn, age of the measurement.
func metricLine(m apiv3.SessionMetricsView, effort *apiv3.SessionEffortSummary, said bool) string {
	return metricLineWithPercent(m, effort, said, 0, false)
}

func metricLineWithPercent(m apiv3.SessionMetricsView, effort *apiv3.SessionEffortSummary, said bool, rawPct float64, hasRawPct bool) string {
	e := ""
	if said {
		e = effortLine(effort)
	}
	_, _, _, model, used, maxWin, pct, age, inTurn, stale, ok := metricFieldsOf(m)
	if !ok {
		l := "no measurement for this session (the connector has not measured it yet)"
		if e != "" {
			l += " · " + e
		}
		return l
	}
	if model == "" {
		model = "unknown model"
	}
	bits := []string{model, e}
	if used != nil {
		c := "context " + formatThousands(int64(*used))
		if maxWin != nil && *maxWin != 0 {
			c += " / " + formatThousands(int64(*maxWin))
		}
		switch {
		case pct != nil:
			c += fmt.Sprintf(" (%d%%)", *pct)
		case hasRawPct:
			c += formatPercentFloat(rawPct)
		}
		bits = append(bits, c)
	}
	if inTurn != nil {
		if *inTurn {
			bits = append(bits, "in a turn")
		} else {
			bits = append(bits, "at rest")
		}
	}
	if age != nil {
		bits = append(bits, "measured "+strconv.Itoa(*age)+" s ago")
	}
	if stale {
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

// formatPercentFloat formats a percentage as an integer when whole, or with its
// decimal otherwise (for legacy servers that emitted non-integer percentages).
func formatPercentFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf(" (%d%%)", int64(v))
	}
	return fmt.Sprintf(" (%s%%)", strconv.FormatFloat(v, 'f', -1, 64))
}

// tokensLine: the session's tokens since its start.
func tokensLine(c *apiv3.SessionUsageSummary, loc *time.Location) string {
	return tokensLineWithRaw(c, nil, loc)
}

func tokensLineWithRaw(c *apiv3.SessionUsageSummary, rawUsage json.RawMessage, loc *time.Location) string {
	if c == nil {
		return ""
	}
	hasRaw := len(rawUsage) > 0 && rawUsage[0] == '{'
	hasField := func(key string) bool {
		if !hasRaw {
			return true
		}
		_, ok := rawIntField(rawUsage, key)
		return ok
	}
	var bits []string
	if hasField("input") {
		bits = append(bits, formatThousands(c.Input)+" input")
	}
	if hasField("output") {
		bits = append(bits, formatThousands(c.Output)+" output")
	}
	if hasField("cache_read") {
		bits = append(bits, formatThousands(c.CacheRead)+" cache read")
	}
	if c.CacheWrite != nil {
		bits = append(bits, formatThousands(*c.CacheWrite)+" cache write")
	}
	if c.Requests != nil {
		bits = append(bits, formatThousands(int64(*c.Requests))+" requests")
	}
	if len(bits) == 0 {
		return ""
	}
	return "tokens since the start: " + strings.Join(bits, " · ") + " (read at " + HM(derefStr(c.At), loc) + ")"
}

// quotaLine: the windows of the account that serves the session.
func quotaLine(q *apiv3.SessionQuotaSummary, loc *time.Location) string {
	if q == nil {
		return ""
	}
	var bits []string
	for _, o := range q.Windows {
		b := o.Window + " "
		switch {
		case o.Utilization == nil:
			b += "?"
		case o.Unit == apiv3.QuotaUnitAmount:
			b += formatPyFloat(*o.Utilization)
		default:
			b += fmt.Sprintf("%.0f%%", *o.Utilization)
		}
		if resets := derefStr(o.ResetsAt); resets != "" {
			b += " (reset " + HM(resets, loc) + ")"
		}
		bits = append(bits, b)
	}
	if len(bits) == 0 {
		return "quota " + q.ToolAccount + ": no measurement"
	}
	return "quota " + q.ToolAccount + ": " + strings.Join(bits, " · ")
}

func orderedCapabilityKeys(caps map[string]apiv3.CapabilityEntry, rawCaps json.RawMessage) []string {
	rawKeys := rawObjectKeys(rawCaps)
	if len(rawKeys) > 0 {
		keys := make([]string, 0, len(caps))
		seen := make(map[string]bool, len(caps))
		for _, k := range rawKeys {
			if _, ok := caps[k]; ok && !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
		return keys
	}
	keys := make([]string, 0, len(caps))
	for k := range caps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (g *Operations) capabilities(a A, _ *string) (Output, error) {
	sid := fmt.Sprint(g.sid)
	if a.Any("session") != nil {
		sid = a.String("session")
	}
	var r apiv3.SessionCapabilitiesResponse
	raw, err := g.getRuntime("/api/v3/sessions/"+sid+"/capabilities", &r)
	if err != nil {
		return Output{}, err
	}
	rawCaps, _ := rawObjectField(rawBytesOf(raw), "capabilities")
	var yes, no []string
	for _, k := range orderedCapabilityKeys(r.Capabilities, rawCaps) {
		v := r.Capabilities[k]
		if v.State == apiv3.CapabilityAnswerYes {
			yes = append(yes, k)
		} else {
			no = append(no, k)
		}
	}
	l := fmt.Sprintf("session %s: %d yes, %d no", sid, len(yes), len(no))
	if r.Source == nil || *r.Source == "" {
		l += " (nothing declared by a connector)"
	}
	lines := []string{l}
	for _, k := range no {
		v := r.Capabilities[k]
		lines = append(lines, "no "+k+": "+OneLine(v.ReasonText(), 200))
	}
	if a.Bool("all") {
		for _, k := range yes {
			x := "yes " + k
			if via := derefStr(r.Capabilities[k].Via); via != "" {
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
	var r apiv3.SetSessionEffortResponse
	raw, err := g.sendRuntime("POST", fmt.Sprintf("/api/v3/sessions/%d/effort", g.sid),
		struct {
			Reasoning any `json:"reasoning"`
		}{Reasoning: a.Any("level")}, &r)
	if err != nil {
		return Output{}, err
	}
	id := "?"
	if r.ID != 0 {
		id = strconv.FormatInt(r.ID, 10)
	} else if s := rawStringField(rawBytesOf(raw), "id"); s != "" {
		id = s
	}
	state := string(r.State)
	if state == "" {
		state = "requested"
	}
	return Output{Text: "ok switches to the effort " + a.String("level") + " at the next turn (action " +
		id + ", " + state + ")", Raw: raw}, nil
}

// HandoffNoteLine: the output of `odea handoff-note` — the successor spawned,
// or the abandonment of the handoff (the handoff note is kept, the session
// stays in place).
func HandoffNoteLine(r *apiv3.HandoffDepositResponse) string {
	var id, state, reason string
	if r != nil && (r.Handoff.ID != 0 || r.Handoff.State != "") {
		if r.Handoff.ID != 0 {
			id = strconv.FormatInt(r.Handoff.ID, 10)
		}
		state = string(r.Handoff.State)
		reason = derefStr(r.Handoff.Reason)
	}
	if state == string(apiv3.HandoffStateAbandoned) {
		if reason == "" {
			reason = "?"
		}
		return "handoff note kept, but relay #" + id + " abandoned: " +
			reason + " — you stay in place, go on with your work"
	}
	line := ""
	if r != nil {
		line = r.Line
	}
	return "ok handoff note deposited (relay #" + id + ") · " + line
}

func (g *Operations) handoffNote(_ A, text *string) (Output, error) {
	var r apiv3.HandoffDepositResponse
	raw, err := g.sendRuntime("POST", fmt.Sprintf("/api/v3/sessions/%d/handoff-note", g.sid),
		struct {
			Note any `json:"note"`
		}{Note: textOf(text)}, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: HandoffNoteLine(&r), Raw: raw}, nil
}
