// The reading operations: threads, thread, read.
package operations

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// -- read --

type legacyThreadStep struct {
	ID     jsonID  `json:"id"`
	Status jsonStr `json:"statut"`
	Text   jsonStr `json:"texte"`
}

func decodeLegacyThreadSteps(raw json.RawMessage) []legacyThreadStep {
	rawSteps := rawArrayObjects(rawBytesOf(raw), "steps")
	if len(rawSteps) == 0 {
		return nil
	}
	steps := make([]legacyThreadStep, 0, len(rawSteps))
	for _, rawStep := range rawSteps {
		var st legacyThreadStep
		if json.Unmarshal(rawStep, &st) == nil {
			steps = append(steps, st)
		}
	}
	return steps
}

func (g *Operations) threads(a A, _ *string) (Output, error) {
	var currentState any = "open"
	if a.Bool("all") {
		currentState = nil
	}
	if a.Bool("visible") {
		return g.directory(currentState, a.Bool("all"))
	}
	ro, raw, err := getMessagingTyped[apiv3.ThreadListResponse](g, "/api/v3/threads"+Q(Param{"state", currentState}, Param{"limit", 200}))
	if err != nil {
		return Output{}, err
	}
	rawItems := rawArrayObjects(rawBytesOf(raw), "items")
	var lines []string
	for i, t := range ro.Items {
		idStr := strconv.FormatInt(t.ID, 10)
		ref := "\"" + OneLine(t.Subject, 80) + "\" (#" + idStr + ")"
		state := string(t.Tier)
		if state == "" {
			state = string(t.State)
		}
		if state != "" {
			ref += " " + state
		}
		bits := []string{ref}
		if t.State != "" && t.State != apiv3.ThreadStateOpen {
			bits = append(bits, string(t.State))
		}
		pc := "?"
		if i < len(rawItems) {
			isNull, val, validInt := msgRawFieldNullOrStrictInt(rawItems[i], "participants_count")
			if validInt {
				pc = strconv.FormatInt(val, 10)
			} else if isNull {
				pc = "None"
			}
		} else if t.ParticipantsCount != 0 {
			pc = strconv.Itoa(t.ParticipantsCount)
		}
		bits = append(bits, pc+" part.")
		if t.OpenRequests != 0 {
			bits = append(bits, strconv.Itoa(t.OpenRequests)+" open request(s)")
		}
		lines = append(lines, strings.Join(bits, " · "))
		if t.Goal != nil && *t.Goal != "" {
			tag := "  goal"
			if t.GoalStale {
				when := ""
				if t.GoalDate != nil && *t.GoalDate != "" {
					when = " on " + *t.GoalDate
				}
				tag += " (set" + when + " — scope changed? odea goal " + idStr + " \"…\" or --confirm)"
			}
			lines = append(lines, tag+" : "+OneLine(*t.Goal, 160))
		}
	}
	if ro.Total != nil {
		if rest := int64(*ro.Total) - int64(len(ro.Items)); rest > 0 {
			lines = append(lines, fmt.Sprintf("+%d more", rest))
		}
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
	ro, raw, err := getMessagingTyped[apiv3.ThreadListResponse](g, "/api/v3/threads"+Q(Param{"state", currentState}, Param{"view", "owner"}, Param{"limit", 200}))
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, t := range ro.Items {
		idStr := strconv.FormatInt(t.ID, 10)
		ref := "\"" + OneLine(t.Subject, 80) + "\" (#" + idStr + ")"
		state := string(t.Tier)
		if state == "" {
			state = string(t.State)
		}
		if state != "" {
			ref += " " + state
		}
		bits := []string{ref}
		if t.State != "" && t.State != apiv3.ThreadStateOpen {
			bits = append(bits, string(t.State))
		}
		bits = append(bits, fmt.Sprintf("%d part.", len(t.Participants)))
		if identityNonEmpty(t.CreatedBy) {
			bits = append(bits, "created by "+formatAgentIdentity(t.CreatedBy))
		}
		switch t.Entry {
		case apiv3.ThreadEntryParticipant:
			bits = append(bits, "you are in")
		case apiv3.ThreadEntryFree:
			bits = append(bits, "open: odea join "+idStr+" \"why you enter\"")
		case apiv3.ThreadEntryRequest:
			bits = append(bits, "odea request-join "+idStr+" <reason>")
		default:
			bits = append(bits, "team thread: through your link only")
		}
		lines = append(lines, strings.Join(bits, " · "))
		if t.Goal != nil && *t.Goal != "" {
			lines = append(lines, "  goal: "+OneLine(*t.Goal, 160))
		}
	}
	if ro.Total != nil {
		if rest := int64(*ro.Total) - int64(len(ro.Items)); rest > 0 {
			lines = append(lines, fmt.Sprintf("+%d more", rest))
		}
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
	t, raw, err := getMessagingTyped[apiv3.ThreadDetail](g, "/api/v3/threads/"+a.String("thread"))
	if err != nil {
		return Output{}, err
	}
	idStr := strconv.FormatInt(t.ID, 10)
	subj := "None"
	if t.Subject != "" || msgRawHasStringField(rawBytesOf(raw), "subject") {
		subj = t.Subject
	}
	state := "None"
	if t.State != "" || msgRawHasStringField(rawBytesOf(raw), "state") {
		state = string(t.State)
	}
	head := "\"" + subj + "\" (#" + idStr + ") — " + state
	if t.Tier != "" {
		head += " (" + string(t.Tier) + ")"
	}
	createdBy := "Odea"
	if t.CreatedBy != nil {
		createdBy = formatAgentIdentity(t.CreatedBy)
	}
	head += ", opened by " + createdBy + " on " + g.hm(t.CreatedAt)
	if t.Mandate.Holder != nil && identityNonEmpty(t.Mandate.Holder) {
		head += " ; mandate: " + formatAgentIdentity(t.Mandate.Holder) + " (" + string(t.Mandate.Mode) + ")"
	}
	lines := []string{head}
	if t.Conclusion != nil && *t.Conclusion != "" {
		lines = append(lines, "Conclusion: "+*t.Conclusion)
	}
	if t.Goal != nil && *t.Goal != "" {
		tag := "Goal"
		if t.GoalStale {
			when := ""
			if t.GoalDate != nil && *t.GoalDate != "" {
				when = " on " + *t.GoalDate
			}
			tag += " (set" + when + " — scope changed? odea goal " + idStr + " \"…\" or --confirm)"
		}
		lines = append(lines, tag+" : "+*t.Goal)
	} else {
		lines = append(lines, "Goal: none — odea goal "+idStr+" <sentence>")
	}
	if steps := decodeLegacyThreadSteps(rawBytesOf(raw)); len(steps) > 0 {
		e := make([]string, 0, len(steps))
		for _, st := range steps {
			e = append(e, st.ID.String()+" ["+st.Status.Val+"] "+OneLine(st.Text.Val, 80))
		}
		lines = append(lines, "Steps: "+strings.Join(e, " · "))
	}
	names := make([]string, 0, len(t.Participants))
	for _, p := range t.Participants {
		var handle, code, role string
		if p.Handle != nil {
			handle = *p.Handle
		}
		if p.SessionCode != nil {
			code = *p.SessionCode
		}
		if p.SessionRole != nil {
			role = *p.SessionRole
		}
		n := formatWhoIdentity(handle, p.Name, code, role)
		if p.Presence != nil && *p.Presence != "" {
			n += " (" + *p.Presence + ")"
		}
		if p.SessionEndedAt != nil && *p.SessionEndedAt != "" {
			n += " (closed)"
		}
		names = append(names, n)
	}
	lines = append(lines, fmt.Sprintf("Participants (%d): ", len(t.Participants))+strings.Join(names, ", "))
	if len(t.PendingInvitations) > 0 {
		rawInvites := rawArrayObjects(rawBytesOf(raw), "pending_invitations")
		l := make([]string, 0, len(t.PendingInvitations))
		for i, xo := range t.PendingInvitations {
			who := xo.Agent
			if who == "" {
				who = xo.TargetAgentName
			}
			if who == "" {
				who = "?"
			}
			exp := ""
			if xo.ExpiresAt != nil {
				exp = *xo.ExpiresAt
			}
			if exp == "" && i < len(rawInvites) {
				exp = msgRawString(rawInvites[i], "expire_le")
			}
			if exp != "" {
				l = append(l, who+" (until "+g.hm(exp)+")")
			} else {
				l = append(l, who)
			}
		}
		lines = append(lines, "Pending invitations: "+strings.Join(l, ", "))
	}
	if len(t.Decisions) > 0 {
		total := int64(len(t.Decisions))
		if _, val, validInt := msgRawFieldNullOrStrictInt(rawBytesOf(raw), "decisions_total"); validInt {
			total = val
		}
		start := max(0, len(t.Decisions)-3)
		var l []string
		for _, d := range t.Decisions[start:] {
			l = append(l, g.hm(d.CreatedAt)+" "+OneLine(d.Text, 100))
		}
		lines = append(lines, "Decisions ("+strconv.FormatInt(total, 10)+", latest): "+strings.Join(l, " · "))
	}
	if t.Me.Participant {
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
		q = Q(Param{"after", a.Any("since")}, Param{"limit", numberOr(a.Any("count"), g.g.Constant("read_next"))})
	case a.Bool("new"):
		q = Q(Param{"limit", numberOr(a.Any("count"), g.g.Constant("read_next"))})
	default:
		q = Q(Param{"before", Huge}, Param{"limit", numberOr(a.Any("count"), g.g.Constant("read_default"))})
	}
	r, raw, err := getMessagingTyped[apiv3.MessagesPageResponse](g, "/api/v3/threads/"+thread+"/messages"+q)
	if err != nil {
		return Output{}, err
	}
	rawItems := rawArrayObjects(rawBytesOf(raw), "items")
	var lines []string
	for i, m := range r.Items {
		var forMe bool
		var reqText string
		if i < len(rawItems) {
			forMe = msgRawObjectFieldBool(rawItems[i], "for", "for_me")
			reqText = msgRawObjectFieldString(rawItems[i], "request", "text")
		}
		lines = append(lines, MessageWithLegacy(m, forMe, reqText, g.tzLocation()))
	}
	if len(r.Items) == 0 {
		note := msgRawString(rawBytesOf(raw), "note")
		if note == "" {
			note = "no message"
		}
		lines = append(lines, note)
	} else if r.HasMore && (a.Any("since") != nil || a.Bool("new")) {
		lines = append(lines, "(more: odea read "+thread+" --since "+strconv.FormatInt(r.Items[len(r.Items)-1].ID, 10)+")")
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func formatReactionLine(reactions []apiv3.ReactionGroup) string {
	if len(reactions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(reactions))
	for _, rx := range reactions {
		entry := rx.Emoji + " " + strconv.Itoa(rx.Count)
		if len(rx.Actors) > 0 {
			entry += " (" + strings.Join(rx.Actors, ", ") + ")"
		}
		parts = append(parts, entry)
	}
	return "reactions: " + strings.Join(parts, " · ")
}

func (g *Operations) message(args A, _ *string) (Output, error) {
	detail, raw, err := getMessagingTyped[apiv3.MessageDetailResponse](g, "/api/v3/messages/"+args.String("id"))
	if err != nil {
		return Output{}, err
	}
	forMe := msgRawObjectFieldBool(rawBytesOf(raw), "for", "for_me")
	reqText := msgRawObjectFieldString(rawBytesOf(raw), "request", "text")
	head := "thread " + strconv.FormatInt(detail.Thread.ID, 10) + " \"" + OneLine(detail.Thread.Subject, 60) + "\""
	if detail.Thread.State != "" {
		head += " (" + string(detail.Thread.State) + ")"
	}
	lines := []string{head, MessageWithLegacy(detail.MessagePageItem, forMe, reqText, g.tzLocation())}
	if detail.Hidden && detail.Content == "" && !detail.Deleted {
		lines = append(lines, "(hidden)")
	}
	if rxLine := formatReactionLine(detail.Reactions); rxLine != "" {
		lines = append(lines, rxLine)
	}
	if detail.Request != nil && detail.Request.AnswerMode == apiv3.QuestionAnswerModeEach && detail.Request.AnswerState != nil {
		lines = append(lines, g.formatEachAnswerState(detail.Request.AnswerState)...)
	} else if detail.Answer != nil {
		lines = append(lines, g.formatSingleRequestAnswer(detail.Answer, rawBytesOf(raw)))
	}
	if detail.Removal != nil {
		lines = append(lines, "withdrawn "+g.hm(detail.Removal.RemovedAt)+": "+OneLine(detail.Removal.Reason, 120))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}
