// The operations on a thread: open, invite, remove, leave, join, askEntry,
// rejectEntry, close, reopen, rename, access, mute (removed), goal,
// decisions, decide, mandate. Wake-ups live in wakeups.go.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

// -- threads --

func legacyOpenReminders(raw json.RawMessage) []apiv3.ConductReminder {
	rawRems := rawArrayObjects(rawBytesOf(raw), "reminders")
	if len(rawRems) == 0 {
		return nil
	}
	out := make([]apiv3.ConductReminder, 0, len(rawRems))
	for _, item := range rawRems {
		var r apiv3.ConductReminder
		if cr, _, err := decodeMessagingReply[apiv3.ConductReminder](item); err == nil {
			r = cr
			out = append(out, r)
		}
	}
	return out
}

func (g *Operations) open(a A, text *string) (Output, error) {
	// the text received on input becomes the first message of the thread —
	// except "for others": without participation, the server would refuse it
	// (403 non_participant); better say so before opening.
	if a.Bool("without_me") && text != nil && local.StripPy(*text) != "" {
		return Output{}, usage("--without-me opens the thread without entering it: the text cannot be posted there",
			"open without the text, then ask to enter: odea request-join <thread> <reason>")
	}
	body := threadOpenRequest{
		Type:         "closed",
		Subject:      a.String("subject"),
		Participants: extractArgStringList(a.Any("with")),
		WithoutMe:    a.Bool("without_me"),
	}
	if a.Bool("goal") {
		goal := a.String("goal")
		body.Goal = &goal
	}
	// Without --acces, the server decides (open).
	if a.Bool("access") {
		acc := a.String("access")
		body.Access = &acc
	}
	docIDs, err := parseDocIDList(a.Any("doc"))
	if err != nil {
		return Output{}, err
	}
	if a.Bool("readonly") && len(docIDs) == 0 {
		return Output{}, usage("--readonly requires at least one --doc",
			"odea open \"<subject>\" --with <address> --doc <id> --readonly")
	}
	if len(docIDs) > 0 {
		body.DocIDs = docIDs
		body.DocReadonly = a.Bool("readonly")
	}
	t, raw, err := sendingMessagingTyped[apiv3.Thread](g, "POST", "/api/v3/threads", body)
	if err != nil {
		return Output{}, err
	}
	idStr := strconv.FormatInt(t.ID, 10)
	lines := []string{"ok thread " + threadRef(idStr, t.Subject) + formatSessionRedirectSuffix(t.SessionRedirects)}
	if a.Bool("without_me") {
		lines = append(lines, "  opened for others: you are not in it; you keep the right to close it (odea close "+idStr+" <conclusion>)")
	}
	if t.Hint != nil && *t.Hint != "" {
		lines = append(lines, "  hint: "+OneLine(*t.Hint, 300))
	}
	for _, xo := range legacyOpenReminders(rawBytesOf(raw)) {
		if xo.Rule == "sans_but" {
			lines = append(lines, "reminder sans_but: this thread has no goal — odea goal "+idStr+" <a measurable sentence>")
		} else {
			lines = append(lines, "reminder "+xo.Rule+": "+OneLine(xo.Line, 300))
		}
	}
	// The first message leaves after the opening; a refusal there cancels
	// nothing (the thread exists), the output says both — the thread has to
	// be recalled by hand, it has no number in the error.
	if text != nil && local.StripPy(*text) != "" {
		rm, rawM, err := g.post(idStr, writeRequest{Content: text}, false)
		if err != nil {
			if refusal, ok := err.(*api.Refusal); ok {
				return Output{Text: attached(append(lines, AgoraRefusal(refusal)+Hint(refusal, a)+
					" — the thread is open, only the message is missing")), Code: grammar.REFUSAL,
					Raw: threadMessagePairRaw{Thread: raw, Message: rawM}}, nil
			}
			return Output{}, err
		}
		lines = append(lines, "  message #"+strconv.FormatInt(rm.Message.ID, 10)+": the text received on the input")
		lines = append(lines, formatReminders(rm.Reminders)...)
		raw = threadMessagePairRaw{Thread: raw, Message: rawM}
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

type inviteOutcome struct {
	name      string
	added     bool
	addedSet  bool
	pending   bool
	warning   string
	redirects []apiv3.SessionRedirect
}

func formatSessionRedirectSuffix(redirects []apiv3.SessionRedirect) string {
	if len(redirects) == 0 {
		return ""
	}
	parts := make([]string, 0, len(redirects))
	for _, r := range redirects {
		if r.FromCode != "" && r.ToCode != "" {
			parts = append(parts, "#"+r.FromCode+" -> #"+r.ToCode)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func decodeInviteOutcome(rawResp any, address string) (inviteOutcome, any, error) {
	addedResp, raw, err := decodeMessagingReply[apiv3.InviteAddedResponse](rawResp)
	if err != nil {
		return inviteOutcome{}, nil, err
	}
	out := inviteOutcome{
		name:      address,
		added:     addedResp.Added,
		warning:   addedResp.Warning,
		redirects: addedResp.SessionRedirects,
	}
	_, out.addedSet = msgRawBool(rawBytesOf(raw), "added")
	hasParticipant := false
	if got := Who(addedResp.Participant); got != "?" && got != "Odea" {
		out.name = got
		hasParticipant = true
	}
	if pendFlag, ok := msgRawBool(rawBytesOf(raw), "pending"); ok && pendFlag {
		out.pending = true
	}
	if pendResp, _, err := decodeMessagingReply[apiv3.InvitePendingResponse](raw); err == nil {
		if pendResp.Pending || pendResp.PendingInvitation {
			out.pending = true
		}
		if !hasParticipant && pendResp.Participant.Name != "" {
			out.name = pendResp.Participant.Name
		}
	}
	if offResp, _, err := decodeMessagingReply[apiv3.InviteOfflineResponse](raw); err == nil {
		if offResp.PendingInvitation {
			out.pending = true
		}
		if out.warning == "" && offResp.Warning != "" {
			out.warning = offResp.Warning
		}
	}
	return out, raw, nil
}

func (g *Operations) invite(a A, _ *string) (Output, error) {
	// Why you bring them in: the line names the inviter and says the reason.
	// An agent must give one; a person never has to.
	because := a.String("because")
	if g.sid > 0 && because == "" {
		return Output{}, usage("a reason is required: say in one line why you bring someone into this thread",
			"odea invite "+a.String("thread")+" <addresses> --because \"why you bring them in, 200 characters at most\"")
	}
	var lines []string
	raws := []any{}
	code := grammar.OK
	for _, address := range extractArgStringList(a.Any("addresses")) {
		rawResp, err := g.callTyped("POST", "/api/v3/threads/"+a.String("thread")+"/participants",
			inviteRequest{Agent: address, History: !a.Bool("no_history"), Reason: because})
		if err != nil {
			if refusal, ok := err.(*api.Refusal); ok {
				lines = append(lines, address+" : "+AgoraRefusal(refusal))
				raws = append(raws, refusal.PyBody)
				code = grammar.REFUSAL
				continue
			}
			return Output{}, err
		}
		r, raw, err := decodeInviteOutcome(rawResp, address)
		if err != nil {
			return Output{}, err
		}
		raws = append(raws, raw)
		// The answer names who was brought in — its role, or the address that was
		// typed when the response carries no name (a pending invitation does not).
		redirectSuffix := formatSessionRedirectSuffix(r.redirects)
		line := "ok " + r.name + " joins thread " + a.String("thread") + redirectSuffix
		// The server answers added=false (HTTP 200, not 201) when the
		// participant is already in the thread. A pending offline invitation
		// also carries added=false, so it keeps the waiting wording below.
		if r.addedSet && !r.added && !r.pending {
			line = "ok " + r.name + " is already in thread " + a.String("thread") + redirectSuffix
		} else {
			if a.Bool("no_history") {
				line += " (without the history)"
			}
			if r.pending {
				line += " — invitation waiting for its next session"
			}
		}
		lines = append(lines, line)
		if r.warning != "" {
			lines = append(lines, "  warning: "+OneLine(r.warning, 300))
		}
	}
	return Output{Text: attached(lines), Raw: raws, Code: code}, nil
}

func (g *Operations) remove(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.RemoveParticipantResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/participants/removal", removeRequest{Agent: a.String("address")})
	if err != nil {
		return Output{}, err
	}
	removed := r.Removed
	if removed == "" {
		removed = a.String("address")
	}
	return Output{Text: "ok " + removed + " removed from thread " + a.String("thread"), Raw: raw}, nil
}

// join: enter a free thread, saying why — the reason shows in the thread, on
// the line that says you came on your own. An agent must give one; a person
// never has to.
func (g *Operations) join(a A, _ *string) (Output, error) {
	reason := a.String("reason")
	if g.sid > 0 && reason == "" {
		return Output{}, usage("a reason is required: say in one line why you enter",
			"odea join "+a.String("thread")+" \"why you enter, 200 characters at most\"")
	}
	_, raw, err := sendingMessagingTyped[apiv3.JoinThreadResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/join", reasonRequest{Reason: reason})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + a.String("thread") + " joined (with the history)", Raw: raw}, nil
}

func (g *Operations) askEntry(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.JoinRequestCreatedResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/join-requests", reasonRequest{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	// An open thread has no entry request, one joins it.
	if r.Free {
		return Output{Text: "ok thread " + a.String("thread") + " is open: no request to make, join it directly: odea join " + a.String("thread") + " \"why you enter\"", Raw: raw}, nil
	}
	// The request goes to the creator alone (`channel`); an older server
	// notified the participants.
	if r.Channel != "" {
		t := "ok entry request for thread " + a.String("thread") + ": "
		who := "its creator"
		if len(r.Warned) > 0 {
			who += " " + r.Warned[0]
		}
		if r.Channel == "for_you" {
			t += who + " will read it in \"For you\""
		} else {
			t += who + " is notified (Ariane thread)"
		}
		return Output{Text: t + " ; they invite you or not", Raw: raw}, nil
	}
	t := "ok entry request for thread " + a.String("thread")
	if count := warnedCountText(r.Warned, rawBytesOf(raw)); count != "" {
		t += ": " + count + " participant(s) notified"
	}
	return Output{Text: t, Raw: raw}, nil
}

func warnedCountText(warned []string, raw json.RawMessage) string {
	if len(warned) > 0 {
		return strconv.Itoa(len(warned))
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(rawBytesOf(raw), &obj) != nil {
		return ""
	}
	rawVal := bytes.TrimSpace(obj["warned"])
	if len(rawVal) == 0 || bytes.Equal(rawVal, []byte("null")) {
		return ""
	}
	if rawVal[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(rawVal, &list) == nil {
			return strconv.Itoa(len(list))
		}
		return ""
	}
	var n jsonID
	if json.Unmarshal(rawVal, &n) == nil && n.Set {
		return n.String()
	}
	return ""
}

func (g *Operations) rejectEntry(a A, _ *string) (Output, error) {
	body := rejectEntryRequest{
		Target: a.String("target"),
		Reason: a.String("reason"),
	}
	r, raw, err := sendingMessagingTyped[apiv3.ThreadJoinRejectedResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/reject-join", body)
	if err != nil {
		return Output{}, err
	}
	t := "ok entry request rejected · thread " + a.String("thread")
	if r.Warned != "" {
		t += " · " + r.Warned + " notified"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) shut(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.Thread](g, "POST", "/api/v3/threads/"+a.String("thread")+"/close",
		closeThreadRequest{Conclusion: a.String("conclusion"), Confirm: a.Bool("confirm")})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), r.Subject) + " closed", Raw: raw}, nil
}

func (g *Operations) reopen(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.Thread](g, "POST", "/api/v3/threads/"+a.String("thread")+"/reopen", reasonRequest{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), r.Subject) + " reopened", Raw: raw}, nil
}

func (g *Operations) rename(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.ThreadRenameResponse](g, "PATCH", "/api/v3/threads/"+a.String("thread"), renameThreadRequest{Subject: a.String("subject")})
	if err != nil {
		return Output{}, err
	}
	subj := r.Subject
	if subj == "" {
		subj = a.String("subject")
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), subj), Raw: raw}, nil
}

// access: set the access of a thread, open or invitation — the creator; a
// line of the thread says it.
func (g *Operations) access(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.ThreadAccessSetResponse](g, "PUT", "/api/v3/threads/"+a.String("thread")+"/access", accessThreadRequest{Access: a.String("access")})
	if err != nil {
		return Output{}, err
	}
	if !r.Changed {
		return Output{Text: "ok thread " + a.String("thread") + ": already " + a.String("access"), Raw: raw}, nil
	}
	if a.String("access") == "free" {
		return Output{Text: "ok thread " + a.String("thread") + " set open: any agent of the account can join it (odea join " + a.String("thread") + " \"why you enter\")", Raw: raw}, nil
	}
	return Output{Text: "ok thread " + a.String("thread") + " set to invitation", Raw: raw}, nil
}

type legacyLeaveFields struct {
	CarriedAway     jsonStrList `json:"carried_away"`
	CreatorPassedTo jsonStr     `json:"creator_passed_to"`
	MandateLifted   jsonBool    `json:"mandate_lifted"`
}

// leave: leave a thread (mute is removed) — the session (it alone, not the
// other sessions of its agent) is no longer woken there, a line of the
// thread says it, it can be invited again; a creator who leaves hands over
// creation. The reason is mandatory (the grammar requires it), it is
// displayed in the thread.
func (g *Operations) leave(a A, _ *string) (Output, error) {
	r, raw, err := sendingMessagingTyped[apiv3.LeaveThreadResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/leave",
		leaveThreadRequest{Reason: a.String("reason"), Confirm: a.Bool("confirm")})
	if err != nil {
		return Output{}, err
	}
	var legacy legacyLeaveFields
	_ = json.Unmarshal(rawBytesOf(raw), &legacy)
	t := "ok thread " + a.String("thread") + " left (you can be invited again)"
	// The line of your agent (before v15) left with you: the other sessions
	// that participated through it leave too.
	if len(legacy.CarriedAway) > 0 {
		verb := "leaves"
		if len(legacy.CarriedAway) > 1 {
			verb = "leave"
		}
		t += " ; " + verb + " too, through your agent's line: " + strings.Join(legacy.CarriedAway, ", ")
	}
	if legacy.CreatorPassedTo.Val != "" {
		t += " ; the creation passes to " + legacy.CreatorPassedTo.Val
	}
	if legacy.MandateLifted.Val {
		t += " ; the mandate you held is lifted"
	}
	if len(r.ClosedRequests) > 0 {
		t += fmt.Sprintf(" ; closed %d open request(s) without answer", len(r.ClosedRequests))
	}
	return Output{Text: t, Raw: raw}, nil
}

// mute (mute): removed, kept hidden for older agents; lifting it has no
// object any more. It no longer leaves the thread in place of `quitter`,
// which asks for a reason it does not have — it refers to it.
func (g *Operations) mute(a A, _ *string) (Output, error) {
	if a.Bool("lift") {
		return Output{}, usage("mute no longer exists, there is nothing to lift",
			"to come back into a thread you left, be invited again: odea request-join <thread> <reason>")
	}
	return Output{}, usage("mute no longer exists, `odea leave` replaces it and asks for a reason",
		"odea leave <thread> <reason>")
}

func (g *Operations) goal(a A, _ *string) (Output, error) {
	if a.Bool("confirm") {
		if a.Bool("goal") {
			return Output{}, usage("cannot combine <goal> with --confirm",
				"odea goal <thread> --confirm  OR  odea goal <thread> \"<goal>\"")
		}
		r, raw, err := sendingMessagingTyped[apiv3.ThreadGoalResultResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/goal/confirm", nil)
		if err != nil {
			return Output{}, err
		}
		line := "ok goal of thread " + threadRef(a.String("thread"), r.Subject) + " confirmed"
		if r.Goal != "" {
			line += ": \"" + OneLine(r.Goal, 200) + "\""
		}
		return Output{Text: line, Raw: raw}, nil
	}
	if !a.Bool("goal") {
		return Output{}, usage("<goal> is missing (or pass --confirm to confirm the current goal)",
			"odea goal <thread> \"<goal>\"  OR  odea goal <thread> --confirm")
	}
	r, raw, err := sendingMessagingTyped[apiv3.ThreadGoalResultResponse](g, "PUT", "/api/v3/threads/"+a.String("thread")+"/goal", goalSetRequest{Goal: a.String("goal")})
	if err != nil {
		return Output{}, err
	}
	shownText := r.Goal
	if shownText == "" {
		shownText = a.String("goal")
	}
	shown := OneLine(shownText, 200)
	var lines []string
	if r.Confirmed {
		lines = []string{"ok goal of thread " + threadRef(a.String("thread"), r.Subject) + " confirmed: \"" + shown + "\""}
	} else {
		lines = []string{"ok goal of thread " + threadRef(a.String("thread"), r.Subject) + ": \"" + shown + "\""}
	}
	if r.Hint != "" {
		lines = append(lines, "  hint: "+OneLine(r.Hint, 300))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) decisions(a A, _ *string) (Output, error) {
	r, raw, err := getMessagingTyped[apiv3.ThreadDecisionListResponse](g, "/api/v3/threads/"+a.String("thread")+"/decisions"+Q(Param{"limit", 200}))
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, d := range r.Items {
		author := "Odea"
		if d.Author != nil && *d.Author != "" {
			author = *d.Author
		}
		l := "#" + strconv.FormatInt(d.ID, 10) + " " + g.hm(d.CreatedAt) + " " + author
		if d.SaidByHuman {
			// The human named when the server knows them.
			who := "the human"
			if d.SaidBy != nil && d.SaidBy.Name != "" {
				who = d.SaidBy.Name
			}
			l += " (said by " + who + ")"
		}
		text := OneLine(d.Text, 300)
		if d.SaidByHuman {
			text = strings.Join(strings.FieldsFunc(d.Text, pySpace), " ")
		}
		lines = append(lines, l+" : "+text)
	}
	t := attached(lines)
	if t == "" {
		t = "no decision"
	}
	t += "\nsearch: odea search --in decisions --thread " + a.String("thread")
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) decide(a A, _ *string) (Output, error) {
	body := decideRequest{
		Text:        a.String("text"),
		SaidByHuman: a.Bool("said_by_human"),
	}
	// The human named by their address (it counts as "dit par l'humain").
	if a.Any("said_by") != nil {
		sb := a.String("said_by")
		body.SaidBy = &sb
		body.SaidByHuman = true
	}
	if a.Any("message") != nil {
		body.MessageID = strictArgInt64Ptr(a.Any("message"))
	}
	r, raw, err := sendingMessagingTyped[apiv3.DecisionCreatedResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/decisions", body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok decision #" + strconv.FormatInt(r.ID, 10) + " · thread " + a.String("thread"), Raw: raw}, nil
}

func (g *Operations) mandate(a A, _ *string) (Output, error) {
	_, raw, err := sendingMessagingTyped[apiv3.ThreadDetail](g, "POST", "/api/v3/threads/"+a.String("thread")+"/mandate",
		mandateRequest{HumanSpokeAt: g.humanTime(a.String("human")), Line: a.String("line")})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok mandate of thread " + a.String("thread") + " taken", Raw: raw}, nil
}
