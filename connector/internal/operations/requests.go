// The request operations: request, ask, requests, show-request, status,
// withdraw-request, take and release (announcement).
package operations

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// -- requests --

type requestCreatePayload struct {
	Question     bool     `json:"question,omitempty"`
	Announcement bool     `json:"announcement,omitempty"`
	AnswerMode   string   `json:"answer_mode,omitempty"`
	Recipients   []string `json:"recipients,omitempty"`
	Options      []string `json:"options,omitempty"`
	Recommended  *int64   `json:"recommended,omitempty"`
	Confidence   *string  `json:"confidence,omitempty"`
	Stakes       *string  `json:"stakes,omitempty"`
	Replaces     []int64  `json:"replaces,omitempty"`
	Additional   bool     `json:"additional,omitempty"`
	Confirm      bool     `json:"confirm,omitempty"`
}

type requestCreateBody struct {
	Content *string              `json:"content"`
	Request requestCreatePayload `json:"request"`
	Summary *string              `json:"summary,omitempty"`
}

type statusRequest struct {
	State      string  `json:"state"`
	EtaMinutes *int64  `json:"eta_minutes,omitempty"`
	Result     *string `json:"result,omitempty"`
}

type withdrawRequestBody struct {
	Reason string `json:"reason"`
}

func rawAnnouncementFromNested(rawObj json.RawMessage) (teamName, line string, has bool) {
	ann := msgRawNestedObject(rawObj, "announcement")
	if len(ann) == 0 {
		return "", "", false
	}
	teamName = msgRawObjectFieldString(ann, "team", "name")
	line = msgRawString(ann, "line")
	return teamName, line, true
}

func (g *Operations) commonRequest(a A, text *string, recipients []string, question bool) (Output, error) {
	var requested requestCreatePayload
	if question {
		requested.Question = true
	}
	// An announcement targets the whole team, without a named recipient.
	if a.Bool("team") {
		if len(recipients) > 0 {
			return Output{}, usage("--team with --to", "an announcement targets the whole team: remove --to")
		}
		requested.Announcement = true
	}
	if len(recipients) > 0 {
		requested.Recipients = recipients
	}
	opts := extractArgStringList(a.Any("option"))
	if len(opts) > 0 {
		requested.Options = opts
	}
	if a.Any("recommend") != nil {
		if len(opts) == 0 {
			return Output{}, usage("--recommend without --option", "provide options first")
		}
		reco, _ := strictArgInt64(a.Any("recommend"))
		if reco < 1 || reco > int64(len(opts)) {
			return Output{}, usage(fmt.Sprintf("--recommend %d: there are %d option(s), numbered from 1", reco, len(opts)),
				"fix --recommend")
		}
		val := reco - 1
		requested.Recommended = &val
	}
	if a.Any("confidence") != nil {
		v := a.String("confidence")
		requested.Confidence = &v
	}
	if a.Any("stakes") != nil {
		v := a.String("stakes")
		requested.Stakes = &v
	}
	if rems := extractArgInt64List(a.Any("replaces")); len(rems) > 0 {
		requested.Replaces = rems
	}
	if a.Bool("additional") {
		requested.Additional = true
	}
	if a.Bool("confirm") {
		requested.Confirm = true
	}
	if a.Bool("each") {
		requested.AnswerMode = string(apiv3.QuestionAnswerModeEach)
	}
	body := requestCreateBody{
		Content: text,
		Request: requested,
	}
	if a.Bool("summary") {
		sum := a.String("summary")
		body.Summary = &sum
	}
	r, raw, err := g.post(a.String("thread"), body, false)
	if err != nil {
		return Output{}, err
	}
	m := r.Message
	lines := []string{"ok request #" + strconv.FormatInt(m.ID, 10) + " · thread " + a.String("thread") + formatSessionRedirectSuffix(r.SessionRedirects)}
	if m.Request != nil {
		var dest []string
		for _, xo := range m.Request.Recipients {
			dest = append(dest, OneLine(xo.Line, 120))
		}
		if len(dest) > 0 {
			lines = append(lines, "to: "+strings.Join(dest, " · "))
		}
	}
	if msgRaw := msgRawNestedObject(rawBytesOf(raw), "message"); len(msgRaw) > 0 {
		if reqRaw := msgRawNestedObject(msgRaw, "request"); len(reqRaw) > 0 {
			if teamName, annLine, hasAnn := rawAnnouncementFromNested(reqRaw); hasAnn {
				if annLine == "" && m.Request != nil && m.Request.Announcement != nil {
					annLine = string(m.Request.Announcement.State)
				}
				lines = append(lines, AnnouncementLine(teamName, annLine))
			}
		}
	}
	lines = append(lines, formatReminders(r.Reminders)...)
	if r.UnwokenNote != "" {
		lines = append(lines, OneLine(r.UnwokenNote, 400))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func extractArgInt64List(v any) []int64 {
	switch x := v.(type) {
	case []int64:
		return x
	case []int:
		out := make([]int64, len(x))
		for i, n := range x {
			out[i] = int64(n)
		}
		return out
	case []any:
		out := make([]int64, 0, len(x))
		for _, item := range x {
			if n, ok := strictArgInt64(item); ok {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

func (g *Operations) ask(a A, text *string) (Output, error) {
	return g.commonRequest(a, text, extractArgStringList(a.Any("to")), false)
}

// question asks a human of the thread a question: `--to` names them; without
// it, the server targets the only human of the thread (several:
// destinataire_requis, with the list). Nothing is hardcoded on the machine
// side.
func (g *Operations) question(a A, text *string) (Output, error) {
	return g.commonRequest(a, text, extractArgStringList(a.Any("to")), true)
}

func (g *Operations) requests(a A, _ *string) (Output, error) {
	currentState := "open"
	if a.Bool("all") {
		currentState = "all"
	}
	path := "/api/v3/me/requests"
	if a.Any("thread") != nil {
		path = "/api/v3/threads/" + a.String("thread") + "/requests"
	}
	r, raw, err := getMessagingTyped[apiv3.MyRequestsResponse](g, path+Q(Param{"state", currentState}, Param{"limit", apiv3.PageLimitMax}))
	if err != nil {
		return Output{}, err
	}
	rawItems := rawArrayObjects(rawBytesOf(raw), "items")
	var lines []string
	for i, d := range r.Items {
		var rawItem json.RawMessage
		if i < len(rawItems) {
			rawItem = rawItems[i]
		}
		var threadLabel string
		hasThread := d.Thread.ID != 0 || d.Thread.Subject != "" ||
			msgRawObjectFieldString(rawItem, "thread", "subject") != ""
		if !hasThread {
			_, hasThread = msgRawObjectFieldID(rawItem, "thread", "id")
		}
		if hasThread {
			threadLabel = "thread " + strconv.FormatInt(d.Thread.ID, 10) + " \"" + OneLine(d.Thread.Subject, 50) + "\""
		} else if tid, ok := msgRawFieldID(rawItem, "thread_id"); ok {
			threadLabel = "thread " + strconv.FormatInt(tid, 10)
		} else {
			threadLabel = "thread None"
		}
		var mine string
		if d.Mine != nil {
			mine = string(d.Mine.State)
		}
		var e string
		if reqRaw := msgRawNestedObject(rawItem, "request"); len(reqRaw) > 0 {
			if teamName, annLine, hasAnn := rawAnnouncementFromNested(reqRaw); hasAnn {
				if annLine == "" {
					annLine = msgRawObjectFieldString(reqRaw, "announcement", "state")
				}
				e = AnnouncementLine(teamName, annLine)
			}
		}
		if e == "" {
			if mine != "" {
				e = "me: " + mine
			} else {
				o := "?"
				if _, openVal, validOpen := msgRawObjectFieldStrictInt(rawItem, "request", "open"); validOpen {
					o = strconv.FormatInt(openVal, 10)
				}
				e = o + " open"
			}
		}
		summaryOrContent := ""
		if d.Summary != nil {
			summaryOrContent = *d.Summary
		}
		if summaryOrContent == "" {
			summaryOrContent = d.Content
		}
		lines = append(lines, "#"+strconv.FormatInt(d.ID, 10)+" "+threadLabel+" · from "+formatMessageAuthor(d.Author)+" "+
			g.hm(d.CreatedAt)+" · "+e+" — "+OneLine(summaryOrContent, 100))
	}
	if rest := int64(r.Total) - int64(len(r.Items)); rest > 0 {
		lines = append(lines, fmt.Sprintf("+%d more", rest))
	}
	t := attached(lines)
	if t == "" {
		t = "no requests"
	}
	return Output{Text: t, Raw: raw}, nil
}

func answerOptionsStrings(opts []int, raw json.RawMessage) []string {
	if len(opts) > 0 {
		out := make([]string, len(opts))
		for i, o := range opts {
			out[i] = strconv.Itoa(o)
		}
		return out
	}
	ansRaw := msgRawNestedObject(rawBytesOf(raw), "answer")
	if len(ansRaw) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(ansRaw, &obj) != nil {
		return nil
	}
	return decodeStrictStringList(obj["options"])
}

func (g *Operations) requested(a A, _ *string) (Output, error) {
	d, raw, err := getMessagingTyped[apiv3.RequestDetailResponse](g, "/api/v3/requests/"+a.String("message"))
	if err != nil {
		return Output{}, err
	}
	lines := []string{"request #" + strconv.FormatInt(d.ID, 10) + " · thread " + strconv.FormatInt(d.Thread.ID, 10) + " \"" + OneLine(d.Thread.Subject, 60) + "\" " +
		"· from " + Who(d.Author) + " " + g.hm(d.CreatedAt),
		d.Content}
	if d.AnswerMode == apiv3.QuestionAnswerModeEach {
		lines = append(lines, "answer mode: each person answers")
	}
	lines = append(lines, CardOptions(d.Options, d.Recommended, d.Confidences, d.Stakes)...)
	for _, l := range SplitLines(d.Request.Text) {
		lines = append(lines, "  → "+l)
	}
	if d.AnswerMode == apiv3.QuestionAnswerModeEach && d.AnswerState != nil {
		lines = append(lines, g.formatEachAnswerState(d.AnswerState)...)
	} else if d.Answer != nil {
		lines = append(lines, g.formatSingleRequestAnswer(d.Answer, rawBytesOf(raw)))
	}
	if d.Removal != nil {
		ret := d.Removal
		lines = append(lines, "withdrawn "+g.hm(ret.RemovedAt)+": "+OneLine(ret.Reason, 120))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) formatSingleRequestAnswer(rep *apiv3.RequestAnswer, raw []byte) string {
	ansOpts := answerOptionsStrings(rep.Options, raw)
	body := strings.Join(ansOpts, ", ")
	if len(ansOpts) > 0 && rep.Body != "" {
		body += " — "
	}
	body += rep.Body
	answerText := strings.Join(strings.FieldsFunc(body, pySpace), " ")
	return "answer from " + Who(rep.AnsweredBy) + " " + g.hm(rep.AnsweredAt) + ": " + answerText
}

func missingPersonLabels(people []apiv3.QuestionMissingPerson) []string {
	out := make([]string, 0, len(people))
	for _, person := range people {
		if person.Handle != "" {
			out = append(out, person.Handle)
		} else if person.Name != "" {
			out = append(out, person.Name)
		}
	}
	return out
}

func (g *Operations) formatEachAnswerState(state *apiv3.QuestionAnswerState) []string {
	var lines []string
	summary := fmt.Sprintf("answers: %d/%d", state.AnsweredCount, state.ExpectedCount)
	if missing := missingPersonLabels(state.Missing); len(missing) > 0 {
		summary += " (waiting for " + strings.Join(missing, ", ") + ")"
	}
	lines = append(lines, summary)
	for _, ans := range state.Answers {
		who := ans.Handle
		if who == "" {
			who = ans.Name
		}
		body := ans.Result
		if body == "" {
			body = ans.Text
		}
		lines = append(lines, "answer from "+who+" "+g.hm(ans.AnsweredAt)+": "+strings.Join(strings.FieldsFunc(body, pySpace), " "))
	}
	if left := missingPersonLabels(state.Left); len(left) > 0 {
		lines = append(lines, "left without answering: "+strings.Join(left, ", "))
	}
	if closed := missingPersonLabels(state.Closed); len(closed) > 0 {
		lines = append(lines, "closed without answering: "+strings.Join(closed, ", "))
	}
	return lines
}

func (g *Operations) status(a A, _ *string) (Output, error) {
	body := statusRequest{
		State:      a.String("state"),
		EtaMinutes: strictArgInt64Ptr(a.Any("eta")),
	}
	if a.Bool("result") {
		res := a.String("result")
		body.Result = &res
	}
	r, raw, err := sendingMessagingTyped[apiv3.UpdateRequestStatusResponse](g, "POST", "/api/v3/requests/"+a.String("message")+"/status", body)
	if err != nil {
		return Output{}, err
	}
	line := r.Status.Line
	if line == "" {
		line = a.String("state")
	}
	return Output{Text: "ok request #" + a.String("message") + " · " + OneLine(line, 200), Raw: raw}, nil
}

func (g *Operations) withdrawRequest(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.WithdrawRequestResponse](g, "POST", "/api/v3/requests/"+a.String("message")+"/withdraw", withdrawRequestBody{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok request #" + a.String("message") + " withdrawn · thread " + strconv.FormatInt(r.ThreadID, 10), Raw: raw}, nil
}

// AnnouncementLine: "team announcement <team> — available" or "… — taken by
// <name>".
func AnnouncementLine(teamName, line string) string {
	if teamName == "" {
		teamName = "?"
	}
	if line == "" {
		line = "?"
	}
	return "team announcement " + teamName + " — " + line
}

func announcementLineFromRawOrState(raw json.RawMessage, state, takenBy string) string {
	if line := msgRawObjectFieldString(rawBytesOf(raw), "announcement", "line"); line != "" {
		return line
	}
	if takenBy != "" {
		return "taken by " + takenBy
	}
	if state == string(apiv3.AnnouncementStateActive) || state == string(apiv3.AnnouncementWireStateOpen) {
		return "available"
	}
	return state
}

// take: volunteer for an announcement.
func (g *Operations) take(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.TakeAnnouncementResponse](g, "POST", "/api/v3/requests/"+a.String("message")+"/take", struct{}{})
	if err != nil {
		return Output{}, err
	}
	line := announcementLineFromRawOrState(rawBytesOf(raw), string(r.Announcement.State), r.Announcement.TakenBy)
	return Output{Text: TakenLine(a.String("message"), r, line), Raw: raw}, nil
}

// TakenLine: the output of `odea take` — the announcement, its thread
// and, if the taking opened it, the 1-1 thread with the announcer.
func TakenLine(m string, r apiv3.TakeAnnouncementResponse, announcementLine string) string {
	if announcementLine == "" {
		announcementLine = announcementLineFromRawOrState(nil, string(r.Announcement.State), r.Announcement.TakenBy)
	}
	line := "ok announcement #" + m + " · " + AnnouncementLine(r.Announcement.Team.Name, announcementLine) +
		" · thread " + strconv.FormatInt(r.ThreadID, 10)
	if r.LiaisonThreadID != nil && *r.LiaisonThreadID != 0 {
		line += " · 1-1 thread #" + strconv.FormatInt(*r.LiaisonThreadID, 10)
	}
	return line
}

// release: give back a taken announcement; it becomes available again.
func (g *Operations) release(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.ReleaseAnnouncementResponse](g, "POST", "/api/v3/requests/"+a.String("message")+"/release", struct{}{})
	if err != nil {
		return Output{}, err
	}
	annLine := announcementLineFromRawOrState(rawBytesOf(raw), string(r.Announcement.State), "")
	return Output{Text: "ok announcement #" + a.String("message") + " released · " + AnnouncementLine(r.Announcement.Team.Name, annLine), Raw: raw}, nil
}
