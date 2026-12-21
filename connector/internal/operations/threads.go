// The operations on a thread: open, invite, remove, leave, join, askEntry,
// rejectEntry, close, reopen, rename, access, mute (removed), goal,
// decisions, decide, mandate; the wake-ups: wake, wakes, removeWake.
package operations

import (
	"encoding/json"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
)

// -- threads --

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
	t, raw, err := sendingTyped[threadOpenResponse](g, "POST", "/api/v3/threads", body)
	if err != nil {
		return Output{}, err
	}
	lines := []string{"ok thread " + threadRef(t.ID.String(), t.Subject.Val)}
	if a.Bool("without_me") {
		lines = append(lines, "  opened for others: you are not in it; you keep the right to close it (odea close "+t.ID.String()+" <conclusion>)")
	}
	if t.Hint.Val != "" {
		lines = append(lines, "  hint: "+OneLine(t.Hint.Val, 300))
	}
	for _, xo := range t.Reminders {
		if xo.Rule.Val == "sans_but" {
			lines = append(lines, "reminder sans_but: this thread has no goal — odea goal "+t.ID.String()+" <a measurable sentence>")
		} else {
			lines = append(lines, "reminder "+xo.Rule.Val+": "+OneLine(xo.Line.Val, 300))
		}
	}
	// The first message leaves after the opening; a refusal there cancels
	// nothing (the thread exists), the output says both — the thread has to
	// be recalled by hand, it has no number in the error.
	if text != nil && local.StripPy(*text) != "" {
		rm, rawM, err := g.post(t.ID.String(), writeRequest{Content: text}, false)
		if err != nil {
			if refusal, ok := err.(*api.Refusal); ok {
				return Output{Text: attached(append(lines, AgoraRefusal(refusal)+Hint(refusal, a)+
					" — the thread is open, only the message is missing")), Code: grammar.REFUSAL,
					Raw: threadMessagePairRaw{Thread: raw, Message: rawM}}, nil
			}
			return Output{}, err
		}
		lines = append(lines, "  message #"+rm.Message.Val.ID.String()+": the text received on the input")
		lines = append(lines, formatReminders(rm.Reminders)...)
		raw = threadMessagePairRaw{Thread: raw, Message: rawM}
	}
	return Output{Text: attached(lines), Raw: raw}, nil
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
		r, raw, err := decodeReply[inviteResponse](rawResp)
		if err != nil {
			return Output{}, err
		}
		raws = append(raws, raw)
		// The answer names who was brought in — its role, or the address that was
		// typed when the response carries no name (a pending invitation does not).
		name := address
		if r.Participant.Set && r.Participant.Val.nonEmpty() {
			if got := formatWhoInfo(r.Participant.Val); got != "?" {
				name = got
			}
		}
		line := "ok " + name + " joins thread " + a.String("thread")
		pending := r.PendingInvitation.Val || r.Pending.Val
		// The server answers added=false (HTTP 200, not 201) when the
		// participant is already in the thread. A pending offline invitation
		// also carries added=false, so it keeps the waiting wording below.
		if r.Added.Set && !r.Added.Val && !pending {
			line = "ok " + name + " is already in thread " + a.String("thread")
		} else {
			if a.Bool("no_history") {
				line += " (without the history)"
			}
			if pending {
				line += " — invitation waiting for its next session"
			}
		}
		lines = append(lines, line)
		if r.Warning.Val != "" {
			lines = append(lines, "  warning: "+OneLine(r.Warning.Val, 300))
		}
	}
	return Output{Text: attached(lines), Raw: raws, Code: code}, nil
}

func (g *Operations) remove(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[removeResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/participants/removal", removeRequest{Agent: a.String("address")})
	if err != nil {
		return Output{}, err
	}
	removed := r.Removed.Val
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
	_, raw, err := sendingTyped[struct{}](g, "POST", "/api/v3/threads/"+a.String("thread")+"/join", reasonRequest{Reason: reason})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + a.String("thread") + " joined (with the history)", Raw: raw}, nil
}

func (g *Operations) askEntry(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[askEntryResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/join-requests", reasonRequest{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	// An open thread has no entry request, one joins it.
	if r.Free.Val {
		return Output{Text: "ok thread " + a.String("thread") + " is open: no request to make, join it directly: odea join " + a.String("thread") + " \"why you enter\"", Raw: raw}, nil
	}
	// The request goes to the creator alone (`channel`); an older server
	// notified the participants.
	if r.Channel.Val != "" {
		t := "ok entry request for thread " + a.String("thread") + ": "
		var names jsonStrList
		_ = json.Unmarshal(r.Warned, &names)
		who := "its creator"
		if len(names) > 0 {
			who += " " + names[0]
		}
		if r.Channel.Val == "for_you" {
			t += who + " will read it in \"For you\""
		} else {
			t += who + " is notified (Ariane thread)"
		}
		return Output{Text: t + " ; they invite you or not", Raw: raw}, nil
	}
	t := "ok entry request for thread " + a.String("thread")
	if count := warnedCountText(r.Warned); count != "" {
		t += ": " + count + " participant(s) notified"
	}
	return Output{Text: t, Raw: raw}, nil
}

func warnedCountText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) == nil {
			return strconv.Itoa(len(list))
		}
		return ""
	}
	var n jsonID
	if json.Unmarshal(raw, &n) == nil && n.Set {
		return n.String()
	}
	return ""
}

func (g *Operations) rejectEntry(a A, _ *string) (Output, error) {
	body := rejectEntryRequest{
		Target: a.String("target"),
		Reason: a.String("reason"),
	}
	r, raw, err := sendingTyped[rejectEntryResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/reject-join", body)
	if err != nil {
		return Output{}, err
	}
	t := "ok entry request rejected · thread " + a.String("thread")
	if r.Warned.Val != "" {
		t += " · " + r.Warned.Val + " notified"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) shut(a A, _ *string) (Output, error) {
	rawResp, err := g.callTyped("POST", "/api/v3/threads/"+a.String("thread")+"/close",
		closeThreadRequest{Conclusion: a.String("conclusion"), Confirm: a.Bool("confirm")})
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[threadSubjectResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), r.Subject.Val) + " closed", Raw: raw}, nil
}

func (g *Operations) reopen(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[threadSubjectResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/reopen", reasonRequest{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), r.Subject.Val) + " reopened", Raw: raw}, nil
}

func (g *Operations) rename(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[threadSubjectResponse](g, "PATCH", "/api/v3/threads/"+a.String("thread"), renameThreadRequest{Subject: a.String("subject")})
	if err != nil {
		return Output{}, err
	}
	subj := r.Subject.Val
	if subj == "" {
		subj = a.String("subject")
	}
	return Output{Text: "ok thread " + threadRef(a.String("thread"), subj), Raw: raw}, nil
}

// access: set the access of a thread, open or invitation — the creator; a
// line of the thread says it.
func (g *Operations) access(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[accessThreadResponse](g, "PUT", "/api/v3/threads/"+a.String("thread")+"/access", accessThreadRequest{Access: a.String("access")})
	if err != nil {
		return Output{}, err
	}
	if !r.Changed.Val {
		return Output{Text: "ok thread " + a.String("thread") + ": already " + a.String("access"), Raw: raw}, nil
	}
	if a.String("access") == "free" {
		return Output{Text: "ok thread " + a.String("thread") + " set open: any agent of the account can join it (odea join " + a.String("thread") + " \"why you enter\")", Raw: raw}, nil
	}
	return Output{Text: "ok thread " + a.String("thread") + " set to invitation", Raw: raw}, nil
}

// leave: leave a thread (mute is removed) — the session (it alone, not the
// other sessions of its agent) is no longer woken there, a line of the
// thread says it, it can be invited again; a creator who leaves hands over
// creation. The reason is mandatory (the grammar requires it), it is
// displayed in the thread.
func (g *Operations) leave(a A, _ *string) (Output, error) {
	r, raw, err := sendingTyped[leaveThreadResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/leave", reasonRequest{Reason: a.String("reason")})
	if err != nil {
		return Output{}, err
	}
	t := "ok thread " + a.String("thread") + " left (you can be invited again)"
	// The line of your agent (before v15) left with you: the other sessions
	// that participated through it leave too.
	if len(r.CarriedAway) > 0 {
		verb := "leaves"
		if len(r.CarriedAway) > 1 {
			verb = "leave"
		}
		t += " ; " + verb + " too, through your agent's line: " + strings.Join(r.CarriedAway, ", ")
	}
	if r.CreatorPassedTo.Val != "" {
		t += " ; the creation passes to " + r.CreatorPassedTo.Val
	}
	if r.MandateLifted.Val {
		t += " ; the mandate you held is lifted"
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
		rawResp, err := g.call("POST", "/api/v3/threads/"+a.String("thread")+"/goal/confirm", nil)
		if err != nil {
			return Output{}, err
		}
		r, raw, err := decodeReply[goalResponse](rawResp)
		if err != nil {
			return Output{}, err
		}
		line := "ok goal of thread " + threadRef(a.String("thread"), r.Subject.Val) + " confirmed"
		if r.Goal.Val != "" {
			line += ": \"" + OneLine(r.Goal.Val, 200) + "\""
		}
		return Output{Text: line, Raw: raw}, nil
	}
	if !a.Bool("goal") {
		return Output{}, usage("<goal> is missing (or pass --confirm to confirm the current goal)",
			"odea goal <thread> \"<goal>\"  OR  odea goal <thread> --confirm")
	}
	r, raw, err := sendingTyped[goalResponse](g, "PUT", "/api/v3/threads/"+a.String("thread")+"/goal", goalSetRequest{Goal: a.String("goal")})
	if err != nil {
		return Output{}, err
	}
	shownText := r.Goal.Val
	if shownText == "" {
		shownText = a.String("goal")
	}
	shown := OneLine(shownText, 200)
	var lines []string
	if r.Confirmed.Val {
		lines = []string{"ok goal of thread " + threadRef(a.String("thread"), r.Subject.Val) + " confirmed: \"" + shown + "\""}
	} else {
		lines = []string{"ok goal of thread " + threadRef(a.String("thread"), r.Subject.Val) + ": \"" + shown + "\""}
	}
	if r.Hint.Val != "" {
		lines = append(lines, "  hint: "+OneLine(r.Hint.Val, 300))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) decisions(a A, _ *string) (Output, error) {
	rawResp, err := g.call("GET", "/api/v3/threads/"+a.String("thread")+"/decisions"+Q(Param{"limit", 200}), nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeReply[decisionsListResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, d := range r.Items {
		author := d.Author.Val
		if author == "" {
			author = "Odea"
		}
		l := "#" + d.ID.String() + " " + HM(d.CreatedAt.Val) + " " + author
		if d.SaidByHuman.Val {
			// The human named when the server knows them.
			who := "the human"
			if d.SaidBy.Val.Name.Val != "" {
				who = d.SaidBy.Val.Name.Val
			}
			l += " (said by " + who + ")"
		}
		lines = append(lines, l+" : "+OneLine(d.Text.Val, 300))
	}
	t := attached(lines)
	if t == "" {
		t = "no decision"
	}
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
	r, raw, err := sendingTyped[idResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/decisions", body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok decision #" + r.ID.String() + " · thread " + a.String("thread"), Raw: raw}, nil
}

func (g *Operations) mandate(a A, _ *string) (Output, error) {
	rawResp, err := g.callTyped("POST", "/api/v3/threads/"+a.String("thread")+"/mandate",
		mandateRequest{HumanSpokeAt: HumanTime(a.String("human")), Line: a.String("line")})
	if err != nil {
		return Output{}, err
	}
	_, raw, err := decodeReply[struct{}](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok mandate of thread " + a.String("thread") + " taken", Raw: raw}, nil
}

// -- wake-ups --

// wakeup: set a wake-up. The words (durations, times, Paris dates) leave as
// they are: the server parses them (a single rule, its refusals name the
// field) — the connector reads none of them. Checked here before sending: one first due time and only one, and
// the end of a periodic wake-up.
func (g *Operations) wakeup(a A, _ *string) (Output, error) {
	body := wakeupCreateRequest{Body: a.String("text")}
	every := a.String("each") != ""
	n := 0
	if v := a.String("in"); v != "" {
		body.In = v
		n++
	}
	if v := a.String("to"); v != "" {
		body.To = v
		n++
	}
	if v := a.String("at"); v != "" {
		body.At = v
		n++
	}
	if every {
		// "each <days>" is said with the time, --to, and nothing else for the
		// first due time.
		if a.String("to") == "" || n != 1 {
			return Output{}, usage("\"each\" goes with the time: --to 09:00, without --in nor --at",
				"--each lun,jeu --to 09:00 --times 8 (Paris time)")
		}
		if a.String("every") != "" {
			return Output{}, usage("--every and --each exclude each other",
				"every N minutes or hours, or each day of the week at a time")
		}
		body.Every = a.String("each")
	} else if n != 1 {
		return Output{}, usage("a first due time is needed, and only one",
			"--in 30m, --to 14:00 or --at \"09/10 14:00\" (Paris time)")
	}
	repeated := every || a.String("every") != ""
	if a.String("every") != "" {
		body.EveryInterval = a.String("every")
	}
	if a.String("until") != "" && a.Any("times") != nil {
		return Output{}, usage("one end, not two: --until or --times",
			"--until 18:00 (a date) or --times 8 (a number of occurrences)")
	}
	if repeated && a.String("until") == "" && a.Any("times") == nil {
		return Output{}, usage("a periodic wake-up has an end",
			"--until 18:00, 09/10, 3h or 2d, or --times 8: as far as needed")
	}
	if !repeated && a.Any("times") != nil {
		return Output{}, usage("--times asks for a repetition",
			"add --every 20m or --each lun --to 09:00, or remove --times")
	}
	if a.String("until") != "" {
		body.Until = a.String("until")
	}
	if a.Any("times") != nil {
		body.Times = strictArgInt64Ptr(a.Any("times"))
	}
	r, raw, err := sendingTyped[wakeupCreateResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/wakeups", body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok " + r.Line.Val, Raw: raw}, nil
}

// WakeupLine: a wake-up in one line (`odea wakes`).
func WakeupLine(r wakeupItem) string {
	l := "#" + r.Number.String()
	if r.State.Val == "active" {
		l += " · next " + r.NextLabel.Val
	} else {
		l += " " + r.State.Val
		if r.EndReason.Val != "" {
			l += " (" + r.EndReason.Val + ")"
		}
	}
	l += " · " + r.Cadence.Val + " · " + r.Times.String() + "/" + r.MaxTimes.String() + " done"
	if r.SetBy.Val != "" {
		l += " · set by " + r.SetBy.Val
	}
	return l + " : " + OneLine(r.Body.Val, 300)
}

func (g *Operations) wakes(a A, _ *string) (Output, error) {
	path := "/api/v3/threads/" + a.String("thread") + "/wakeups"
	if a.Bool("all") {
		path += Q(Param{"all", "true"})
	}
	r, raw, err := getTyped[wakesListResponse](g, path)
	if err != nil {
		return Output{}, err
	}
	lines := make([]string, 0, len(r.Items))
	for _, x := range r.Items {
		lines = append(lines, WakeupLine(x))
	}
	t := attached(lines)
	if t == "" {
		t = "no active wake-up in thread " + a.String("thread")
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) removeWake(a A, _ *string) (Output, error) {
	rawResp, err := g.call("DELETE", "/api/v3/threads/"+a.String("thread")+"/wakeups/"+a.String("n"), nil)
	if err != nil {
		return Output{}, err
	}
	_, raw, err := decodeReply[struct{}](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok wake-up " + a.String("n") + " of thread " + a.String("thread") + " removed", Raw: raw}, nil
}
