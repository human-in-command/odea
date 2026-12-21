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
func answerClause(a *pulseAnswer) string {
	if a == nil || a.absent {
		return ""
	}
	switch a.Reason.String() {
	case "subscription_suspended":
		return "its subscription is suspended by its owner"
	case "subscription_paused":
		if until := a.Until.String(); until != "" {
			return "its subscription is out of credit or paused, until " + clockOf(until)
		}
		return "its subscription is out of credit or paused"
	}
	return ""
}

// clockOf: a moment at a glance, HH:MM (Paris time) the same day, the date and
// the time otherwise; the value as is when it cannot be read.
func clockOf(value string) string {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	if err != nil {
		return value
	}
	local := t.In(Paris)
	now := Now().In(Paris)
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
func sessionQuadruplet(ag *pulseAgent, se *pulseSession) string {
	account := strings.TrimSpace(se.AccountLabel.String())
	if account == "" {
		account = strings.TrimSpace(se.Provider.String())
	}
	model := strings.TrimSpace(se.Model.String())
	if account == "" && model == "" {
		return ""
	}
	var parts []string
	if m := strings.TrimSpace(ag.Machine.String()); m != "" {
		parts = append(parts, m)
	}
	if tool := strings.TrimSpace(ag.AgentType.String()); tool != "" {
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

func (g *Operations) pulse(a A, _ *string) (Output, error) {
	params := []Param{{"machine", a.Any("machine")}, {"agent", a.Any("agent")}, {"limit", 200}}
	if p := strings.TrimSpace(a.String("project")); p != "" {
		params = append(params, Param{"project", p})
	}
	if a.Bool("all") {
		params = append(params, Param{"all", "true"})
	}
	var resp pulseResponse
	raw, err := g.getRuntime("/api/v3/pulse"+Q(params...), &resp)
	if err != nil {
		return Output{}, err
	}
	if len(bytes.TrimSpace(resp.Trees)) > 0 {
		var trees []apiv3.PulsePersonTree
		if !bytes.Equal(bytes.TrimSpace(resp.Trees), []byte("null")) {
			if err := json.Unmarshal(resp.Trees, &trees); err != nil {
				return Output{}, fmt.Errorf("decode pulse trees: %w", err)
			}
		}
		t := formatPulseTrees(trees)
		if t == "" {
			t = "nobody"
		}
		return Output{Text: t, Raw: raw}, nil
	}
	var lines []string
	without := 0
	for idx := range resp.Items {
		ag := &resp.Items[idx]
		if len(ag.Sessions) == 0 {
			without++
			continue
		}
		for sIdx := range ag.Sessions {
			se := &ag.Sessions[sIdx]
			t := ag.Handle.String()
			code := se.Code.String()
			hasCode := code != ""
			if hasCode {
				t += "#" + code
			}
			if role := se.Role.String(); role != "" {
				t += " \"" + role + "\""
			}
			if !hasCode {
				sid := se.SessionID.String()
				if sid == "" {
					sid = se.ID.String()
				}
				t += " #" + sid
			}
			rawState := se.State.String()
			if rawState == "" {
				rawState = "?"
			}
			state := stateLabel(rawState)
			if c := answerClause(se.Answer); c != "" {
				state += " : " + c
			}
			bits := []string{t, state}
			if quad := sessionQuadruplet(ag, se); quad != "" {
				bits = append(bits, quad)
			}
			// the tool is disconnected on the session's machine.
			if d := se.Disconnection; d != nil && !d.absent && d.Body.String() != "" {
				bits[1] += " : " + d.Body.String()
			}
			// a guard of its connector refuses to deliver to it.
			if lb := se.DeliveryBlocked; lb != nil && !lb.absent && lb.Reason.String() != "" {
				bits[1] += " : delivery blocked: " + lb.Reason.String()
			}
			if pres := se.Presence.String(); pres != "" {
				p := pres
				if note := se.PresenceNote.String(); note != "" {
					p += " (" + note + ")"
				}
				bits = append(bits, p)
			}
			// the requested termination of the session (or its recent
			// failure, which a termination without thread asks again) reads
			// in the pulse.
			if end := se.End; end != nil && !end.absent {
				if end.State.String() == "failed" {
					l := "end failed (action " + end.Action.String() + ")"
					if d := end.Reason.String(); d != "" {
						l += " : " + cutEnd(d)
					}
					bits = append(bits, l)
				} else {
					bits = append(bits, "end requested (action "+end.Action.String()+")")
				}
			}
			lines = append(lines, strings.Join(bits, " · "))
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
	return strings.Join(bits, " · ")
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

func (g *Operations) sign(a A, _ *string) (Output, error) {
	var r struct {
		To laxString `json:"to"`
	}
	raw, err := g.sendRuntime("POST", "/api/v3/breadcrumbs", struct {
		To       any `json:"to"`
		ThreadID any `json:"thread_id"`
		Line     any `json:"line"`
	}{To: a.Any("address"), ThreadID: a.Any("thread"), Line: a.Any("line")}, &r)
	if err != nil {
		return Output{}, err
	}
	to := r.To.String()
	if to == "" {
		to = a.String("address")
	}
	return Output{Text: "ok signaled " + to + " · thread " + a.String("thread"), Raw: raw}, nil
}

func (g *Operations) breadcrumbs(a A, _ *string) (Output, error) {
	var items []breadcrumbItem
	var rawItems []json.RawMessage
	more := 0
	var tail string
	if a.Any("since") != nil {
		var r struct {
			Items      laxSlice[json.RawMessage] `json:"items"`
			HasMore    laxBool                   `json:"has_more"`
			NextCursor laxString                 `json:"next_cursor"`
		}
		if _, err := g.getRuntime("/api/v3/breadcrumbs"+Q(Param{"after", a.Any("since")}, Param{"limit", 50}), &r); err != nil {
			return Output{}, err
		}
		for _, rawIt := range r.Items {
			var it breadcrumbItem
			if json.Unmarshal(rawIt, &it) == nil && !it.absent {
				items = append(items, it)
				rawItems = append(rawItems, rawIt)
			}
		}
		if r.HasMore {
			tail = r.NextCursor.String()
		}
	} else {
		var cursorMark any
		for i := 0; i < BreadcrumbPages; i++ {
			var r struct {
				Items      laxSlice[json.RawMessage] `json:"items"`
				HasMore    laxBool                   `json:"has_more"`
				NextCursor laxString                 `json:"next_cursor"`
			}
			if _, err := g.getRuntime("/api/v3/breadcrumbs"+Q(Param{"after", cursorMark}, Param{"limit", 200}), &r); err != nil {
				return Output{}, err
			}
			for _, rawIt := range r.Items {
				var it breadcrumbItem
				if json.Unmarshal(rawIt, &it) == nil && !it.absent {
					items = append(items, it)
					rawItems = append(rawItems, rawIt)
				}
			}
			if !r.HasMore || r.NextCursor.String() == "" {
				break
			}
			cursorMark = r.NextCursor.String()
		}
		more = max(0, len(items)-BreadcrumbsShown)
		items = items[more:]
		rawItems = rawItems[more:]
	}
	var lines []string
	if more > 0 {
		lines = append(lines, fmt.Sprintf("(+%d older)", more))
	}
	for _, e := range items {
		lines = append(lines, "#"+e.ID.String()+" "+HM(e.CreatedAt.String())+" "+OneLine(e.Line.String(), 300))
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
