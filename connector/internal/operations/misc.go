// The other operations: pulse, signal, breadcrumbs.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// -- the others --

// stateLabels: the plain label of a raw state from `domain/pulse.py`
// (`listening`, `busy`, `unreachable`, `inactive`, `ended`) — same
// words as the front's `ETAT_SESSION` (`static/js/noyau.js`), `inactive`
// shown as "unreachable" like there (the pulse does not need to tell them
// apart, only expiry does on the server side).
var stateLabels = map[string]string{
	"listening":   "listening",
	"busy":        "busy",
	"hibernated":  "standby (wakes on a human message, or one that asks it something)",
	"unreachable": "unreachable",
	"inactive":    "unreachable",
	"ended":       "ended",
	// One state, its reason beside it (#895): an open session that cannot
	// answer for now.
	"will_not_answer": "will not answer for now",
}

// answerClause: why a session will not answer for now, in one clause. The
// server decided and said why; this only puts it in words.
func answerClause(a *apiv3.PulseAnswer, loc *time.Location) string {
	if a == nil {
		return ""
	}
	switch a.Reason {
	case "subscription_suspended":
		return "its subscription is suspended by its owner"
	case "subscription_paused":
		if until := derefStr(a.Until); until != "" {
			return "its subscription is out of credit or paused, until " + clockOf(until, loc)
		}
		return "its subscription is out of credit or paused"
	}
	return ""
}

// clockOf: a moment at a glance, HH:MM in loc the same day, the date and
// the time otherwise; the value as is when it cannot be read.
func clockOf(value string, loc *time.Location) string {
	if loc == nil {
		loc = Paris
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	if err != nil {
		return value
	}
	local := t.In(loc)
	now := Now().In(loc)
	if local.Year() == now.Year() && local.YearDay() == now.YearDay() {
		return local.Format("15:04")
	}
	return local.Format("2006-01-02 15:04")
}

// stateLabel: the plain word, or the raw value if unknown (a never seen
// state must not disappear silently).
func stateLabel(raw string) string {
	if l, ok := stateLabels[raw]; ok {
		return l
	}
	return raw
}

// cutEnd: the reason of a failed termination, held in one pulse line.
func cutEnd(d string) string {
	r := []rune(d)
	if len(r) <= 80 {
		return d
	}
	return string(r[:79]) + "…"
}

// sessionQuadruplet formats the coherent machine · tool · subscription · model
// address suffix for a pulse session line when subscription or model metadata
// is present on the session payload.
func sessionQuadruplet(ag *apiv3.PulseAgentItem, se *apiv3.PulseSession) string {
	account := strings.TrimSpace(derefStr(se.AccountLabel))
	if account == "" {
		account = strings.TrimSpace(derefStr(se.Provider))
	}
	model := strings.TrimSpace(derefStr(se.Model))
	if account == "" && model == "" {
		return ""
	}
	var parts []string
	if m := strings.TrimSpace(ag.Machine); m != "" {
		parts = append(parts, m)
	}
	if tool := strings.TrimSpace(ag.AgentType); tool != "" {
		parts = append(parts, tool)
	}
	if account != "" {
		parts = append(parts, account)
	}
	if model != "" {
		parts = append(parts, model)
	}
	return strings.Join(parts, " · ")
}

func formatPulseLegacyEnd(rawEnd json.RawMessage) string {
	tr := bytes.TrimSpace(rawEnd)
	if len(tr) == 0 || tr[0] != '{' {
		return ""
	}
	action := rawStringField(tr, "action")
	if rawStringField(tr, "state") == "failed" {
		l := "end failed (action " + action + ")"
		if d := rawStringField(tr, "reason"); d != "" {
			l += " : " + cutEnd(d)
		}
		return l
	}
	return "end requested (action " + action + ")"
}

func (g *Operations) pulse(a A, _ *string) (Output, error) {
	params := make([]Param, 0, 6)
	if a.Has("machine") {
		params = append(params, Param{"machine", a.String("machine")})
	}
	if a.Has("agent") {
		params = append(params, Param{"agent", a.String("agent")})
	}
	params = append(params, Param{"limit", "200"})
	if p := strings.TrimSpace(a.String("project")); p != "" {
		params = append(params, Param{"project", p})
	}
	if a.Bool("all") {
		params = append(params, Param{"all", "true"})
	}
	if a.Has("thread") {
		params = append(params, Param{"thread", a.String("thread")})
	}
	resp, raw, err := answeredRuntime[apiv3.PulseResponse](g, "GET", "/api/v3/pulse"+Q(params...), nil)
	if err != nil {
		return Output{}, err
	}
	if rawTrees, hasTrees := rawObjectField(raw, "trees"); hasTrees {
		var trees []apiv3.PulsePersonTree
		if !bytes.Equal(rawTrees, []byte("null")) {
			if err := json.Unmarshal(rawTrees, &trees); err != nil {
				return Output{}, fmt.Errorf("decode pulse trees: %w", err)
			}
		}
		t := formatPulseTrees(trees)
		if t == "" {
			t = "nobody"
		}
		if w := formatPulseScheduledWakeups(resp.ScheduledWakeups); w != "" {
			t += "\n\n" + w
		}
		if notice := formatPulseScopeNotice(resp.ScopeProject, resp.HiddenListeningSessions); notice != "" {
			t += "\n" + notice
		}
		return Output{Text: t, Raw: raw}, nil
	}
	rawItemsField, _ := rawObjectField(raw, "items")
	rawAgents := rawJSONObjects(rawItemsField)
	var lines []string
	without := 0
	for idx := range resp.Items {
		ag := &resp.Items[idx]
		if len(ag.Sessions) == 0 {
			without++
			continue
		}
		var rawSessions []json.RawMessage
		if idx < len(rawAgents) {
			if rs, ok := rawObjectField(rawAgents[idx], "sessions"); ok {
				rawSessions = rawJSONObjects(rs)
			}
		}
		for sIdx := range ag.Sessions {
			se := &ag.Sessions[sIdx]
			var rawSess json.RawMessage
			if sIdx < len(rawSessions) {
				rawSess = rawSessions[sIdx]
			}
			lines = append(lines, formatPulseSessionLine(ag, se, rawSess, g.tzLocation()))
		}
	}
	if without > 0 {
		lines = append(lines, fmt.Sprintf("+%d agent(s) without an open session", without))
	}
	t := attached(lines)
	if t == "" {
		t = "nobody"
	}
	return Output{Text: t, Raw: raw}, nil
}

func formatPulseSessionLine(ag *apiv3.PulseAgentItem, se *apiv3.PulseSession, rawSess json.RawMessage, loc *time.Location) string {
	t := ag.Handle
	hasCode := se.Code != ""
	if hasCode {
		t += "#" + se.Code
	}
	if role := derefStr(se.Role); role != "" {
		t += " \"" + role + "\""
	}
	if !hasCode {
		sid := ""
		if se.SessionID != 0 {
			sid = strconv.FormatInt(se.SessionID, 10)
		} else if id, ok := rawIntField(rawSess, "id"); ok {
			sid = strconv.FormatInt(id, 10)
		}
		t += " #" + sid
	}
	rawState := string(se.State)
	if rawState == "" {
		rawState = "?"
	}
	state := stateLabel(rawState)
	if c := answerClause(se.Answer, loc); c != "" {
		state += " : " + c
	}
	bits := []string{t, state}
	if quad := sessionQuadruplet(ag, se); quad != "" {
		bits = append(bits, quad)
	}
	// the tool is disconnected on the session's machine.
	if d := se.Disconnection; d != nil {
		msg := d.Text
		if msg == "" {
			msg = rawStringField(rawSess, "disconnection", "body")
		}
		if msg != "" {
			bits[1] += " : " + msg
		}
	}
	// a guard of its connector refuses to deliver to it.
	if lb := se.DeliveryBlocked; lb != nil && lb.Reason != "" {
		bits[1] += " : delivery blocked: " + lb.Reason
	}
	if se.Presence != nil && *se.Presence != "" {
		p := string(*se.Presence)
		if note := derefStr(se.PresenceNote); note != "" {
			p += " (" + note + ")"
		}
		bits = append(bits, p)
	}
	if actBit := formatPulseActivity(se.Activity); actBit != "" {
		bits = append(bits, actBit)
	}
	// legacy end object on older servers (canonical v3 carries *string).
	if rawEnd, ok := rawObjectField(rawSess, "end"); ok {
		if endBit := formatPulseLegacyEnd(rawEnd); endBit != "" {
			bits = append(bits, endBit)
		}
	}
	return strings.Join(bits, " · ")
}

func formatPulseTrees(trees []apiv3.PulsePersonTree) string {
	var lines []string
	for _, tree := range trees {
		if len(tree.Roots) == 0 {
			continue
		}
		person := strings.TrimSpace(tree.Person)
		if person == "" {
			if tree.OwnerUserID != 0 {
				person = "person #" + strconv.FormatInt(tree.OwnerUserID, 10)
			} else {
				person = "person"
			}
		}
		lines = append(lines, person)
		appendPulseTreeNodes(&lines, tree.Roots, 0)
	}
	return attached(lines)
}

func appendPulseTreeNodes(lines *[]string, nodes []apiv3.PulseTreeNode, depth int) {
	indent := strings.Repeat("  ", depth+1)
	for _, node := range nodes {
		*lines = append(*lines, indent+formatPulseTreeNodeLine(node, depth))
		if len(node.Children) > 0 {
			appendPulseTreeNodes(lines, node.Children, depth+1)
		}
	}
}

func formatPulseTreeNodeLine(node apiv3.PulseTreeNode, depth int) string {
	handle := node.Handle
	code := node.Code
	title := handle
	if code != "" {
		title += "#" + code
	}
	if node.Role != nil && *node.Role != "" {
		title += " \"" + *node.Role + "\""
	}
	if code == "" && strings.Contains(handle, "@") && node.SessionID != 0 {
		title += " #" + strconv.FormatInt(node.SessionID, 10)
	}
	rawState := string(node.State)
	if rawState == "" {
		rawState = "?"
	}
	state := stateLabel(rawState)
	bits := []string{title, state}
	if depth == 0 && node.Launcher != nil && *node.Launcher != "" {
		bits = append(bits, "launched by "+*node.Launcher)
	}
	if thBit := formatPulseLaunchThread(node.LaunchThread); thBit != "" {
		bits = append(bits, thBit)
	}
	if actBit := formatPulseActivity(node.Activity); actBit != "" {
		bits = append(bits, actBit)
	}
	return strings.Join(bits, " · ")
}

func formatPulseActivity(act *apiv3.PulseSessionActivity) string {
	if act == nil {
		return ""
	}
	threadUnit := "threads"
	if act.OpenThreads == 1 {
		threadUnit = "thread"
	}
	peerUnit := "peers"
	if act.Interlocutors == 1 {
		peerUnit = "peer"
	}
	msgPart := fmt.Sprintf("%d sent/%d recv", act.MessagesSent, act.MessagesReceived)
	if act.MessagesPerHour > 0 {
		msgPart += fmt.Sprintf(" (%.1f/h)", act.MessagesPerHour)
	}
	return fmt.Sprintf("%d %s, %d %s, %s", act.OpenThreads, threadUnit, act.Interlocutors, peerUnit, msgPart)
}

func formatPulseLaunchThread(lt *apiv3.PulseLaunchThread) string {
	if lt == nil || lt.ThreadID == 0 {
		return ""
	}
	thBit := "thread " + strconv.FormatInt(lt.ThreadID, 10)
	if subj := strings.TrimSpace(lt.Subject); subj != "" {
		thBit += " \"" + subj + "\""
	}
	if lt.Goal != nil {
		if goal := strings.TrimSpace(*lt.Goal); goal != "" {
			thBit += " — goal: " + goal
		}
	}
	return thBit
}

func formatPulseScopeNotice(scopeProject *string, hidden *int) string {
	if scopeProject == nil || strings.TrimSpace(*scopeProject) == "" {
		return ""
	}
	proj := strings.TrimSpace(*scopeProject)
	n := 0
	if hidden != nil {
		n = *hidden
	}
	unit := "listening sessions"
	if n == 1 {
		unit = "listening session"
	}
	return fmt.Sprintf("Showing project %s only (%d %s in other projects hidden — run odea pulse --all)", proj, n, unit)
}

func formatPulseScheduledWakeups(wakeups []apiv3.PulseScheduledWakeup) string {
	if len(wakeups) == 0 {
		return ""
	}
	lines := []string{"Wake-ups"}
	for _, wakeup := range wakeups {
		lines = append(lines, "  "+formatPulseScheduledWakeupLine(wakeup))
	}
	return attached(lines)
}

func formatPulseScheduledWakeupLine(wakeup apiv3.PulseScheduledWakeup) string {
	threadLabel := "thread " + strconv.FormatInt(wakeup.ThreadID, 10)
	if subj := strings.TrimSpace(wakeup.ThreadSubject); subj != "" {
		threadLabel += " \"" + subj + "\""
	}
	bits := []string{threadLabel, "#" + strconv.Itoa(wakeup.Number)}
	if wakeup.Paused {
		bits = append(bits, "paused")
	}
	if wakeup.NextLabel != nil && strings.TrimSpace(*wakeup.NextLabel) != "" {
		bits = append(bits, "next "+strings.TrimSpace(*wakeup.NextLabel))
	} else if wakeup.NextFireAt != nil && strings.TrimSpace(*wakeup.NextFireAt) != "" {
		bits = append(bits, "next "+strings.TrimSpace(*wakeup.NextFireAt))
	}
	if wakeup.Recurrence != nil && strings.TrimSpace(*wakeup.Recurrence) != "" {
		bits = append(bits, strings.TrimSpace(*wakeup.Recurrence))
	}
	if wakeup.SetBy != nil && strings.TrimSpace(*wakeup.SetBy) != "" {
		bits = append(bits, "set by "+strings.TrimSpace(*wakeup.SetBy))
	}
	line := strings.Join(bits, " · ")
	if wakeup.Summary != nil {
		if summary := OneLine(*wakeup.Summary, 200); summary != "" {
			line += " : " + summary
		}
	}
	return line
}

func (g *Operations) sign(a A, _ *string) (Output, error) {
	var r apiv3.SendBreadcrumbResponse
	raw, err := g.sendRuntime("POST", "/api/v3/breadcrumbs", struct {
		To       string `json:"to"`
		ThreadID *int64 `json:"thread_id"`
		Line     string `json:"line"`
	}{To: a.String("address"), ThreadID: argInt64Ptr(a, "thread"), Line: a.String("line")}, &r)
	if err != nil {
		return Output{}, err
	}
	to := r.To
	if to == "" {
		to = a.String("address")
	}
	return Output{Text: "ok signaled " + to + " · thread " + a.String("thread"), Raw: raw}, nil
}

func nextBreadcrumbCursor(r *apiv3.BreadcrumbsPageResponse, raw json.RawMessage) string {
	if r.NextCursor != nil {
		return strconv.FormatInt(*r.NextCursor, 10)
	}
	return rawStringField(raw, "next_cursor")
}

func (g *Operations) breadcrumbs(a A, _ *string) (Output, error) {
	var items []apiv3.BreadcrumbItem
	var rawItems []json.RawMessage
	more := 0
	var tail string
	if a.Has("since") {
		var r apiv3.BreadcrumbsPageResponse
		rawPage, err := g.getRuntime("/api/v3/breadcrumbs"+Q(Param{"after", a.String("since")}, Param{"limit", "50"}), &r)
		if err != nil {
			return Output{}, err
		}
		items = append(items, r.Items...)
		if rawList, ok := rawObjectField(escapedRaw(rawPage), "items"); ok {
			rawItems = append(rawItems, rawJSONObjects(rawList)...)
		}
		if r.HasMore {
			tail = nextBreadcrumbCursor(&r, rawPage)
		}
	} else {
		var cursorMark string
		for i := 0; i < BreadcrumbPages; i++ {
			var r apiv3.BreadcrumbsPageResponse
			params := make([]Param, 0, 2)
			if cursorMark != "" {
				params = append(params, Param{"after", cursorMark})
			}
			params = append(params, Param{"limit", "200"})
			rawPage, err := g.getRuntime("/api/v3/breadcrumbs"+Q(params...), &r)
			if err != nil {
				return Output{}, err
			}
			items = append(items, r.Items...)
			if rawList, ok := rawObjectField(escapedRaw(rawPage), "items"); ok {
				rawItems = append(rawItems, rawJSONObjects(rawList)...)
			}
			nextCur := nextBreadcrumbCursor(&r, rawPage)
			if !r.HasMore || nextCur == "" {
				break
			}
			cursorMark = nextCur
		}
		more = max(0, len(items)-BreadcrumbsShown)
		items = items[more:]
		if more <= len(rawItems) {
			rawItems = rawItems[more:]
		}
	}
	var lines []string
	if more > 0 {
		lines = append(lines, fmt.Sprintf("(+%d older)", more))
	}
	for _, e := range items {
		idStr := ""
		if e.ID != 0 {
			idStr = strconv.FormatInt(e.ID, 10)
		}
		lines = append(lines, "#"+idStr+" "+g.hm(e.CreatedAt)+" "+OneLine(e.Line, 300))
	}
	if tail != "" {
		lines = append(lines, "(more: odea breadcrumbs --since "+tail+")")
	}
	t := attached(lines)
	if t == "" {
		t = "nothing"
	}
	if rawItems == nil {
		rawItems = []json.RawMessage{}
	}
	return Output{Text: t, Raw: struct {
		Items []json.RawMessage `json:"items"`
	}{Items: rawItems}}, nil
}
