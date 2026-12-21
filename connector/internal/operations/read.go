// The reading operations: threads, thread, read.
package operations

import (
	"fmt"
	"strconv"
	"strings"
)

// -- read --

type threadListItem struct {
	ID                jsonID               `json:"id"`
	Subject           jsonStr              `json:"subject"`
	Tier              jsonStr              `json:"tier"`
	State             jsonStr              `json:"state"`
	ParticipantsCount jsonInt              `json:"participants_count"`
	OpenRequests      jsonInt              `json:"open_requests"`
	Goal              jsonStr              `json:"goal"`
	GoalStale         jsonBool             `json:"goal_stale"`
	GoalDate          jsonStr              `json:"goal_date"`
	Participants      jsonObjList[whoInfo] `json:"participants"`
	CreatedBy         jsonObj[whoInfo]     `json:"created_by"`
	Entry             jsonStr              `json:"entry"`
}

type threadsListResponse struct {
	Items jsonObjList[threadListItem] `json:"items"`
	Total jsonInt                     `json:"total"`
}

type threadMandate struct {
	Holder jsonObj[whoInfo] `json:"holder"`
	Mode   jsonStr          `json:"mode"`
}

type threadStep struct {
	ID     jsonID  `json:"id"`
	Status jsonStr `json:"statut"`
	Text   jsonStr `json:"texte"`
}

type threadParticipant struct {
	Handle         jsonStr `json:"handle"`
	Name           jsonStr `json:"name"`
	SessionCode    jsonID  `json:"session_code"`
	SessionRole    jsonStr `json:"session_role"`
	Presence       jsonStr `json:"presence"`
	SessionEndedAt jsonStr `json:"session_ended_at"`
}

type threadInvitation struct {
	Agent           jsonStr `json:"agent"`
	TargetAgentName jsonStr `json:"target_agent_name"`
	ExpiresAt       jsonStr `json:"expires_at"`
	ExpireLe        jsonStr `json:"expire_le"`
}

type threadDecision struct {
	CreatedAt jsonStr `json:"created_at"`
	Text      jsonStr `json:"text"`
}

type threadMe struct {
	Participant jsonBool `json:"participant"`
}

type threadDetailResponse struct {
	ID                 jsonID                         `json:"id"`
	Subject            jsonStr                        `json:"subject"`
	State              jsonStr                        `json:"state"`
	Tier               jsonStr                        `json:"tier"`
	CreatedBy          jsonObj[whoInfo]               `json:"created_by"`
	CreatedAt          jsonStr                        `json:"created_at"`
	Mandate            jsonObj[threadMandate]         `json:"mandate"`
	Conclusion         jsonStr                        `json:"conclusion"`
	Goal               jsonStr                        `json:"goal"`
	GoalStale          jsonBool                       `json:"goal_stale"`
	GoalDate           jsonStr                        `json:"goal_date"`
	Steps              jsonObjList[threadStep]        `json:"steps"`
	Participants       jsonObjList[threadParticipant] `json:"participants"`
	PendingInvitations jsonObjList[threadInvitation]  `json:"pending_invitations"`
	Decisions          jsonObjList[threadDecision]    `json:"decisions"`
	DecisionsTotal     jsonInt                        `json:"decisions_total"`
	Me                 jsonObj[threadMe]              `json:"me"`
}

type messagesListResponse struct {
	Items   jsonObjList[messageItem] `json:"items"`
	Note    jsonStr                  `json:"note"`
	HasMore jsonBool                 `json:"has_more"`
}

func (g *Operations) threads(a A, _ *string) (Output, error) {
	var currentState any = "open"
	if a.Bool("all") {
		currentState = nil
	}
	if a.Bool("visible") {
		return g.directory(currentState, a.Bool("all"))
	}
	r, err := g.call("GET", "/api/v3/threads"+Q(Param{"state", currentState}, Param{"limit", 200}), nil)
	if err != nil {
		return Output{}, err
	}
	ro, raw, err := decodeReply[threadsListResponse](r)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, t := range ro.Items {
		ref := "\"" + OneLine(t.Subject.Val, 80) + "\" (#" + t.ID.String() + ")"
		state := t.Tier.Val
		if state == "" {
			state = t.State.Val
		}
		if state != "" {
			ref += " " + state
		}
		bits := []string{ref}
		if t.State.Val != "" && t.State.Val != "open" {
			bits = append(bits, t.State.Val)
		}
		pc := "?"
		if t.ParticipantsCount.Set {
			pc = strconv.FormatInt(t.ParticipantsCount.Val, 10)
		} else if t.ParticipantsCount.Null {
			pc = "None"
		}
		bits = append(bits, pc+" part.")
		if t.OpenRequests.Val != 0 {
			bits = append(bits, strconv.FormatInt(t.OpenRequests.Val, 10)+" open request(s)")
		}
		lines = append(lines, strings.Join(bits, " · "))
		if t.Goal.Val != "" {
			tag := "  goal"
			if t.GoalStale.Val {
				when := ""
				if t.GoalDate.Val != "" {
					when = " on " + t.GoalDate.Val
				}
				tag += " (set" + when + " — scope changed? odea goal " + t.ID.String() + " \"…\" or --confirm)"
			}
			lines = append(lines, tag+" : "+OneLine(t.Goal.Val, 160))
		}
	}
	if rest := ro.Total.Val - int64(len(ro.Items)); rest > 0 {
		lines = append(lines, fmt.Sprintf("+%d more", rest))
	}
	t := attached(lines)
	if t == "" {
		if a.Bool("all") {
			t = "no thread"
		} else {
			t = "no open thread"
		}
	}
	return Output{Text: t, Raw: raw}, nil
}

// directory: all the threads the machine's owner sees, whether the session is
// in them or not — without their content. Each line says how to get in:
// already in, join alone (open thread), ask the creator, or through an
// availability only (team thread).
func (g *Operations) directory(currentState any, all bool) (Output, error) {
	r, err := g.call("GET", "/api/v3/threads"+Q(Param{"state", currentState}, Param{"view", "owner"}, Param{"limit", 200}), nil)
	if err != nil {
		return Output{}, err
	}
	ro, raw, err := decodeReply[threadsListResponse](r)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, t := range ro.Items {
		ref := "\"" + OneLine(t.Subject.Val, 80) + "\" (#" + t.ID.String() + ")"
		state := t.Tier.Val
		if state == "" {
			state = t.State.Val
		}
		if state != "" {
			ref += " " + state
		}
		bits := []string{ref}
		if t.State.Val != "" && t.State.Val != "open" {
			bits = append(bits, t.State.Val)
		}
		bits = append(bits, fmt.Sprintf("%d part.", len(t.Participants)))
		if t.CreatedBy.Set && t.CreatedBy.Val.nonEmpty() {
			bits = append(bits, "created by "+formatWhoInfo(t.CreatedBy.Val))
		}
		switch t.Entry.Val {
		case "participant":
			bits = append(bits, "you are in")
		case "free":
			bits = append(bits, "open: odea join "+t.ID.String()+" \"why you enter\"")
		case "request":
			bits = append(bits, "odea request-join "+t.ID.String()+" <reason>")
		default:
			bits = append(bits, "team thread: through your link only")
		}
		lines = append(lines, strings.Join(bits, " · "))
		if t.Goal.Val != "" {
			lines = append(lines, "  goal: "+OneLine(t.Goal.Val, 160))
		}
	}
	if rest := ro.Total.Val - int64(len(ro.Items)); rest > 0 {
		lines = append(lines, fmt.Sprintf("+%d more", rest))
	}
	t := attached(lines)
	if t == "" {
		if all {
			t = "no thread"
		} else {
			t = "no open thread"
		}
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) thread(a A, _ *string) (Output, error) {
	rawResp, err := g.call("GET", "/api/v3/threads/"+a.String("thread"), nil)
	if err != nil {
		return Output{}, err
	}
	t, raw, err := decodeReply[threadDetailResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	subj := "None"
	if t.Subject.Set {
		subj = t.Subject.Val
	}
	state := "None"
	if t.State.Set {
		state = t.State.Val
	}
	head := "\"" + subj + "\" (#" + t.ID.String() + ") — " + state
	if t.Tier.Val != "" {
		head += " (" + t.Tier.Val + ")"
	}
	createdBy := "Odea"
	if t.CreatedBy.Set {
		createdBy = formatWhoInfo(t.CreatedBy.Val)
	}
	head += ", opened by " + createdBy + " on " + HM(t.CreatedAt.Val)
	if t.Mandate.Set && t.Mandate.Val.Holder.Set && t.Mandate.Val.Holder.Val.nonEmpty() {
		head += " ; mandate: " + formatWhoInfo(t.Mandate.Val.Holder.Val) + " (" + t.Mandate.Val.Mode.Val + ")"
	}
	lines := []string{head}
	if t.Conclusion.Val != "" {
		lines = append(lines, "Conclusion: "+t.Conclusion.Val)
	}
	if t.Goal.Val != "" {
		tag := "Goal"
		if t.GoalStale.Val {
			when := ""
			if t.GoalDate.Val != "" {
				when = " on " + t.GoalDate.Val
			}
			tag += " (set" + when + " — scope changed? odea goal " + t.ID.String() + " \"…\" or --confirm)"
		}
		lines = append(lines, tag+" : "+t.Goal.Val)
	} else {
		lines = append(lines, "Goal: none — odea goal "+t.ID.String()+" <sentence>")
	}
	if len(t.Steps) > 0 {
		e := make([]string, 0, len(t.Steps))
		for _, st := range t.Steps {
			e = append(e, st.ID.String()+" ["+st.Status.Val+"] "+OneLine(st.Text.Val, 80))
		}
		lines = append(lines, "Steps: "+strings.Join(e, " · "))
	}
	names := make([]string, 0, len(t.Participants))
	for _, p := range t.Participants {
		n := formatWhoInfo(whoInfo{
			Handle:      p.Handle,
			Name:        p.Name,
			SessionCode: p.SessionCode,
			SessionRole: p.SessionRole,
		})
		if p.Presence.Val != "" {
			n += " (" + p.Presence.Val + ")"
		}
		if p.SessionEndedAt.Val != "" {
			n += " (closed)"
		}
		names = append(names, n)
	}
	lines = append(lines, fmt.Sprintf("Participants (%d): ", len(t.Participants))+strings.Join(names, ", "))
	if len(t.PendingInvitations) > 0 {
		l := make([]string, 0, len(t.PendingInvitations))
		for _, xo := range t.PendingInvitations {
			who := xo.Agent.Val
			if who == "" {
				who = xo.TargetAgentName.Val
			}
			if who == "" {
				who = "?"
			}
			exp := xo.ExpiresAt.Val
			if exp == "" {
				exp = xo.ExpireLe.Val
			}
			if exp != "" {
				l = append(l, who+" (until "+HM(exp)+")")
			} else {
				l = append(l, who)
			}
		}
		lines = append(lines, "Pending invitations: "+strings.Join(l, ", "))
	}
	if len(t.Decisions) > 0 {
		total := int64(len(t.Decisions))
		if t.DecisionsTotal.Set {
			total = t.DecisionsTotal.Val
		}
		start := max(0, len(t.Decisions)-3)
		var l []string
		for _, d := range t.Decisions[start:] {
			l = append(l, HM(d.CreatedAt.Val)+" "+OneLine(d.Text.Val, 100))
		}
		lines = append(lines, "Decisions ("+strconv.FormatInt(total, 10)+", latest): "+strings.Join(l, " · "))
	}
	if t.Me.Val.Participant.Val {
		lines = append(lines, "Me: participant")
	} else {
		lines = append(lines, "Me: not a participant")
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func numberOr(v any, fallback int) any {
	if n, ok := strictArgInt64(v); ok && n != 0 {
		return n
	}
	return int64(fallback)
}

func (g *Operations) read(a A, _ *string) (Output, error) {
	thread := a.String("thread")
	var q string
	switch {
	case a.Any("since") != nil:
		q = Q(Param{"after", a.Any("since")}, Param{"limit", numberOr(a.Any("count"), g.g.Constant("lire_suite"))})
	case a.Bool("new"):
		q = Q(Param{"limit", numberOr(a.Any("count"), g.g.Constant("lire_suite"))})
	default:
		q = Q(Param{"before", Huge}, Param{"limit", numberOr(a.Any("count"), g.g.Constant("lire_defaut"))})
	}
	rawResp, err := g.call("GET", "/api/v3/threads/"+thread+"/messages"+q, nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[messagesListResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, m := range r.Items {
		lines = append(lines, Message(m))
	}
	if len(r.Items) == 0 {
		note := r.Note.Val
		if note == "" {
			note = "no message"
		}
		lines = append(lines, note)
	} else if r.HasMore.Val && (a.Any("since") != nil || a.Bool("new")) {
		lines = append(lines, "(more: odea read "+thread+" --since "+r.Items[len(r.Items)-1].ID.String()+")")
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}
