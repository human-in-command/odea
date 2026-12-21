// The request operations: request, ask, requests, show-request, status,
// withdraw-request, take and release (announcement).
package operations

import (
	"fmt"
	"strconv"
	"strings"
)

// -- requests --

type announcementTeam struct {
	Name jsonStr `json:"name"`
}

type announcementObj struct {
	Team jsonObj[announcementTeam] `json:"team"`
	Line jsonStr                   `json:"line"`
}

type recipientLineObj struct {
	Line jsonStr `json:"line"`
}

type requestMetaObj struct {
	Recipients   jsonObjList[recipientLineObj] `json:"recipients"`
	Announcement jsonObj[announcementObj]      `json:"announcement"`
	Open         jsonInt                       `json:"open"`
	Text         jsonStr                       `json:"text"`
}

type requestCreatePayload struct {
	Question     bool     `json:"question,omitempty"`
	Announcement bool     `json:"announcement,omitempty"`
	Recipients   []string `json:"recipients,omitempty"`
	Options      []string `json:"options,omitempty"`
	Recommended  *int64   `json:"recommended,omitempty"`
	Replaces     []int64  `json:"replaces,omitempty"`
	Additional   bool     `json:"additional,omitempty"`
	Confirm      bool     `json:"confirm,omitempty"`
}

type requestCreateBody struct {
	Content *string              `json:"content"`
	Request requestCreatePayload `json:"request"`
	Summary *string              `json:"summary,omitempty"`
}

type requestThreadRef struct {
	ID      jsonID  `json:"id"`
	Subject jsonStr `json:"subject"`
}

type requestMineObj struct {
	State jsonStr `json:"state"`
}

type requestListItem struct {
	ID        jsonID                    `json:"id"`
	ThreadID  jsonID                    `json:"thread_id"`
	CreatedAt jsonStr                   `json:"created_at"`
	Summary   jsonStr                   `json:"summary"`
	Content   jsonStr                   `json:"content"`
	Author    jsonObj[whoInfo]          `json:"author"`
	Thread    jsonObj[requestThreadRef] `json:"thread"`
	Mine      jsonObj[requestMineObj]   `json:"mine"`
	Request   jsonObj[requestMetaObj]   `json:"request"`
}

type requestsListResponse struct {
	Items jsonObjList[requestListItem] `json:"items"`
	Total jsonInt                      `json:"total"`
}

type requestAnswerObj struct {
	Options    jsonStrList      `json:"options"`
	Body       jsonStr          `json:"body"`
	AnsweredBy jsonObj[whoInfo] `json:"answered_by"`
	AnsweredAt jsonStr          `json:"answered_at"`
}

type requestRemovalObj struct {
	RemovedAt jsonStr `json:"removed_at"`
	Reason    jsonStr `json:"reason"`
}

type requestDetailResponse struct {
	ID          jsonID                     `json:"id"`
	Content     jsonStr                    `json:"content"`
	CreatedAt   jsonStr                    `json:"created_at"`
	Thread      jsonObj[requestThreadRef]  `json:"thread"`
	Author      jsonObj[whoInfo]           `json:"author"`
	Options     jsonStrList                `json:"options"`
	Recommended jsonInt                    `json:"recommended"`
	Request     jsonObj[requestMetaObj]    `json:"request"`
	Answer      jsonObj[requestAnswerObj]  `json:"answer"`
	Removal     jsonObj[requestRemovalObj] `json:"removal"`
}

type statusRequest struct {
	State      string  `json:"state"`
	EtaMinutes *int64  `json:"eta_minutes,omitempty"`
	Result     *string `json:"result,omitempty"`
}

type statusDetail struct {
	Line jsonStr `json:"line"`
}

type statusResponse struct {
	Status jsonObj[statusDetail] `json:"status"`
}

type withdrawRequestBody struct {
	Reason string `json:"reason"`
}

type withdrawResponse struct {
	ThreadID jsonID `json:"thread_id"`
}

type takeResponse struct {
	ThreadID        jsonID                   `json:"thread_id"`
	LiaisonThreadID jsonID                   `json:"liaison_thread_id"`
	Announcement    jsonObj[announcementObj] `json:"announcement"`
}

type releaseResponse struct {
	Announcement jsonObj[announcementObj] `json:"announcement"`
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
	if rems := extractArgInt64List(a.Any("replaces")); len(rems) > 0 {
		requested.Replaces = rems
	}
	if a.Bool("additional") {
		requested.Additional = true
	}
	if a.Bool("confirm") {
		requested.Confirm = true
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
	m := r.Message.Val
	lines := []string{"ok request #" + m.ID.String() + " · thread " + a.String("thread")}
	req := m.Request.Val
	var dest []string
	for _, xo := range req.Recipients {
		dest = append(dest, OneLine(xo.Line.Val, 120))
	}
	if len(dest) > 0 {
		lines = append(lines, "to: "+strings.Join(dest, " · "))
	}
	if req.Announcement.Set {
		lines = append(lines, AnnouncementLine(req.Announcement.Val))
	}
	lines = append(lines, formatReminders(r.Reminders)...)
	if r.UnwokenNote.Val != "" {
		lines = append(lines, OneLine(r.UnwokenNote.Val, 400))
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
	var dest []string
	if a.Bool("to") {
		dest = []string{a.String("to")}
	}
	return g.commonRequest(a, text, dest, true)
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
	rawResp, err := g.call("GET", path+Q(Param{"state", currentState}, Param{"limit", 200}), nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[requestsListResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, d := range r.Items {
		var threadLabel string
		if d.Thread.Set && (d.Thread.Val.ID.Set || d.Thread.Val.Subject.Set) {
			threadLabel = "thread " + d.Thread.Val.ID.String() + " \"" + OneLine(d.Thread.Val.Subject.Val, 50) + "\""
		} else {
			tid := "None"
			if d.ThreadID.Set {
				tid = d.ThreadID.String()
			}
			threadLabel = "thread " + tid
		}
		mine := d.Mine.Val.State.Val
		req := d.Request.Val
		var e string
		if req.Announcement.Set {
			e = AnnouncementLine(req.Announcement.Val)
		} else if mine != "" {
			e = "me: " + mine
		} else {
			o := "?"
			if req.Open.Set {
				o = strconv.FormatInt(req.Open.Val, 10)
			}
			e = o + " open"
		}
		summaryOrContent := d.Summary.Val
		if summaryOrContent == "" {
			summaryOrContent = d.Content.Val
		}
		lines = append(lines, "#"+d.ID.String()+" "+threadLabel+" · from "+whoText(d.Author)+" "+
			HM(d.CreatedAt.Val)+" · "+e+" — "+OneLine(summaryOrContent, 100))
	}
	if rest := r.Total.Val - int64(len(r.Items)); rest > 0 {
		lines = append(lines, fmt.Sprintf("+%d more", rest))
	}
	t := attached(lines)
	if t == "" {
		t = "no requests"
	}
	return Output{Text: t, Raw: raw}, nil
}

func whoText(a jsonObj[whoInfo]) string {
	if !a.Set {
		return "Odea"
	}
	return formatWhoInfo(a.Val)
}

func (g *Operations) requested(a A, _ *string) (Output, error) {
	rawResp, err := g.call("GET", "/api/v3/requests/"+a.String("message"), nil)
	if err != nil {
		return Output{}, err
	}
	d, raw, err := decodeReply[requestDetailResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	lines := []string{"request #" + d.ID.String() + " · thread " + d.Thread.Val.ID.String() + " \"" + OneLine(d.Thread.Val.Subject.Val, 60) + "\" " +
		"· from " + whoText(d.Author) + " " + HM(d.CreatedAt.Val),
		d.Content.Val}
	lines = append(lines, Options(d.Options, d.Recommended)...)
	for _, l := range SplitLines(d.Request.Val.Text.Val) {
		lines = append(lines, "  → "+l)
	}
	if d.Answer.Set {
		rep := d.Answer.Val
		body := strings.Join(rep.Options, ", ")
		if len(rep.Options) > 0 && rep.Body.Val != "" {
			body += " — "
		}
		body += rep.Body.Val
		lines = append(lines, "answer from "+whoText(rep.AnsweredBy)+" "+HM(rep.AnsweredAt.Val)+": "+OneLine(body, 400))
	}
	if d.Removal.Set {
		ret := d.Removal.Val
		lines = append(lines, "withdrawn "+HM(ret.RemovedAt.Val)+": "+OneLine(ret.Reason.Val, 120))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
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
	rawResp, err := g.callTyped("POST", "/api/v3/requests/"+a.String("message")+"/status", body)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[statusResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	line := r.Status.Val.Line.Val
	if line == "" {
		line = a.String("state")
	}
	return Output{Text: "ok request #" + a.String("message") + " · " + OneLine(line, 200), Raw: raw}, nil
}

func (g *Operations) withdrawRequest(a A, _ *string) (Output, error) {
	rawResp, err := g.callTyped("POST", "/api/v3/requests/"+a.String("message")+"/withdraw", withdrawRequestBody{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[withdrawResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok request #" + a.String("message") + " withdrawn · thread " + r.ThreadID.String(), Raw: raw}, nil
}

// AnnouncementLine: "team announcement <team> — available" or "… — taken by
// <name>".
func AnnouncementLine(an announcementObj) string {
	teamName := an.Team.Val.Name.Val
	if teamName == "" {
		teamName = "?"
	}
	line := an.Line.Val
	if line == "" {
		line = "?"
	}
	return "team announcement " + teamName + " — " + line
}

// take: volunteer for an announcement.
func (g *Operations) take(a A, _ *string) (Output, error) {
	rawResp, err := g.callTyped("POST", "/api/v3/requests/"+a.String("message")+"/take", struct{}{})
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[takeResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: TakenLine(a.String("message"), r), Raw: raw}, nil
}

// TakenLine: the output of `odea take` — the announcement, its thread
// and, if the taking opened it, the 1-1 thread with the announcer.
func TakenLine(m string, r takeResponse) string {
	line := "ok announcement #" + m + " · " + AnnouncementLine(r.Announcement.Val) +
		" · thread " + r.ThreadID.String()
	if r.LiaisonThreadID.Truthy() {
		line += " · 1-1 thread #" + r.LiaisonThreadID.String()
	}
	return line
}

// release: give back a taken announcement; it becomes available again.
func (g *Operations) release(a A, _ *string) (Output, error) {
	rawResp, err := g.callTyped("POST", "/api/v3/requests/"+a.String("message")+"/release", struct{}{})
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[releaseResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok announcement #" + a.String("message") + " released · " + AnnouncementLine(r.Announcement.Val), Raw: raw}, nil
}
