package eventlegacy

import "strings"

// ParseDocActorFiles parses `X added N files to "T"` and its French twin.
func ParseDocActorFiles(s string) (actor, count, title string, ok bool) {
	left, rest, k := CutTokenAny(s, "added", "a ajouté")
	if !k {
		return "", "", "", false
	}
	count, rest, k = ParseDigits(rest)
	if !k {
		return "", "", "", false
	}
	unit, rest := TakeWord(rest)
	if unit != "file" && unit != "files" && unit != "fichier" && unit != "fichiers" {
		return "", "", "", false
	}
	l, r, k := CutToken(rest, "to")
	if !k || l != "" {
		l, r, k = CutToken(rest, "à")
	}
	if !k || l != "" {
		return "", "", "", false
	}
	title, tail, k := ParseQuotedSpan(r)
	if !k || TrimProse(tail) != "" {
		return "", "", "", false
	}
	return left, count, title, true
}

// ParseDocActorUpdated parses `X updated "T" (vN)` and its French twin.
func ParseDocActorUpdated(s string) (actor, title, ver string, ok bool) {
	left, rest, k := CutTokenAny(s, "updated", "a mis à jour")
	if !k {
		return "", "", "", false
	}
	title, tail, k := ParseQuotedSpan(rest)
	if !k {
		return "", "", "", false
	}
	t := TrimProse(tail)
	if !strings.HasPrefix(t, "(v") || !strings.HasSuffix(t, ")") || len(t) < 4 {
		return "", "", "", false
	}
	if _, rem, ok := ParseDigits(t[2 : len(t)-1]); !ok || rem != "" {
		return "", "", "", false
	}
	return left, title, t[2 : len(t)-1], true
}

// ParseDocActorTitled parses `X <verb> "T"` (EN) and `X <verb> «T»` (FR) for single-title document verbs.
func ParseDocActorTitled(s string, verbs ...string) (string, string, bool) {
	for _, verb := range verbs {
		if left, rest, k := CutToken(s, verb); k {
			if title, tail, k2 := ParseQuotedSpan(rest); k2 && TrimProse(tail) == "" {
				return left, title, true
			}
		}
	}
	return "", "", false
}

// ParseDocFeedback parses the deck-feedback line (EN and FR), keeping the optional "(summary)" segment.
func ParseDocFeedback(s string) (actor, title, summary string, ok bool) {
	left, rest, k := CutTokenAny(s, "sent feedback on", "a envoyé ses retours sur")
	if !k {
		return "", "", "", false
	}
	title, tail, k := ParseQuotedSpan(rest)
	if !k {
		return "", "", "", false
	}
	t := TrimProse(tail)
	if strings.HasPrefix(t, "(") {
		j := strings.IndexByte(t, ')')
		if j < 0 {
			return "", "", "", false
		}
		summary = TrimProse(t[1:j])
		t = TrimProse(t[j+1:])
	}
	if t != "" && !strings.HasPrefix(t, "—") {
		return "", "", "", false
	}
	return left, title, summary, true
}

// ParseDocHeadTitledBy parses `Head "T" <verb> by X` shapes and returns the matched verb.
func ParseDocHeadTitledBy(s string, heads, verbs []string) (title, actor, verb string, ok bool) {
	rest := ""
	for _, h := range heads {
		if r, k := CutLit(s, h); k {
			rest = r
			break
		}
	}
	if rest == "" {
		return "", "", "", false
	}
	title, tail, k := ParseQuotedSpan(rest)
	if !k {
		return "", "", "", false
	}
	for _, v := range verbs {
		if l, r, k2 := CutToken(tail, v); k2 && l == "" && TrimProse(r) != "" {
			return title, TrimProse(r), v, true
		}
	}
	return "", "", "", false
}

func parseBlockOfSegment(t string) (block, title string, ok bool) {
	open := "(block"
	i := strings.Index(t, open)
	if i < 0 {
		open = "(bloc"
		if i = strings.Index(t, open); i < 0 {
			return "", "", false
		}
	}
	block, rest, k := ParseDigits(strings.TrimLeft(t[i+len(open):], " \t"))
	if !k {
		return "", "", false
	}
	l, r, k := CutToken(rest, "of")
	if !k || l != "" {
		l, r, k = CutToken(rest, "de")
	}
	if !k || l != "" {
		return "", "", false
	}
	title, tail, k := ParseQuotedSpan(r)
	if !k || TrimProse(tail) != ")" {
		return "", "", false
	}
	return block, title, true
}

// ParseBlockStatusLine parses the block-status prose (EN and FR).
func ParseBlockStatusLine(s string) (actor, excerpt, label, block, title string, ok bool) {
	actor, rest, k := CutToken(s, "marked")
	if !k {
		if actor, rest, k = CutToken(s, "a marqué"); !k {
			return "", "", "", "", "", false
		}
	}
	excerpt, tail, k := ParseQuotedSpan(rest)
	if !k || !strings.HasPrefix(strings.TrimLeft(tail, " \t"), ":") {
		return "", "", "", "", "", false
	}
	t := strings.TrimLeft(tail, " \t")[1:]
	mark := "(block"
	i := strings.Index(t, mark)
	if i < 0 {
		mark = "(bloc"
		if i = strings.Index(t, mark); i < 0 {
			return "", "", "", "", "", false
		}
	}
	label = TrimProse(t[:i])
	block, title, k = parseBlockOfSegment(t[i:])
	if !k || actor == "" || excerpt == "" || label == "" {
		return "", "", "", "", "", false
	}
	return actor, excerpt, label, block, title, true
}

// ParseBlockRemarkLine parses the block-remark prose (EN and FR).
func ParseBlockRemarkLine(s string) (actor, excerpt, block, title string, ok bool) {
	actor, rest, k := CutToken(s, "wrote a remark on")
	if !k {
		if actor, rest, k = CutToken(s, "a écrit une remarque sur"); !k {
			return "", "", "", "", false
		}
	}
	excerpt, tail, k := ParseQuotedSpan(rest)
	if !k {
		return "", "", "", "", false
	}
	block, title, k = parseBlockOfSegment(strings.TrimLeft(tail, " \t"))
	if !k || actor == "" || excerpt == "" {
		return "", "", "", "", false
	}
	return actor, excerpt, block, title, true
}

// ParseDocRemarkLine parses the document-remark prose (EN and FR).
func ParseDocRemarkLine(s string) (actor, title string, ok bool) {
	for _, tok := range []string{"wrote a remark on", "a écrit une remarque sur"} {
		if actor, rest, k := CutToken(s, tok); k {
			if title, tail, k2 := ParseQuotedSpan(rest); k2 && TrimProse(tail) == "" && actor != "" {
				return actor, title, true
			}
		}
	}
	return "", "", false
}

// ParseReqWithdrawnGoLine parses "X withdrew request #N" with its optional reason.
func ParseReqWithdrawnGoLine(s string) (actor, id, reason string, ok bool) {
	actor, rest, k := CutToken(s, "withdrew request")
	if !k || !strings.HasPrefix(rest, "#") {
		return "", "", "", false
	}
	id, rest, k = ParseDigits(rest[1:])
	if !k {
		return "", "", "", false
	}
	r := TrimProse(rest)
	if r == "" {
		return actor, id, "", true
	}
	if !strings.HasPrefix(r, "—") {
		return "", "", "", false
	}
	t := strings.TrimLeft(r[len("—"):], " \t")
	if !strings.HasPrefix(t, "reason:") || TrimProse(t[len("reason:"):]) == "" {
		return "", "", "", false
	}
	return actor, id, TrimProse(t[len("reason:"):]), true
}

// ParseReqWithdrawnForeignLine parses the legacy request-withdrawn prose (EN and FR).
func ParseReqWithdrawnForeignLine(s string) (id, actor, reason string, ok bool) {
	rest := ""
	if r, k := CutLit(s, "Request #"); k {
		rest = r
	} else if r, k := CutLit(s, "Demande #"); k {
		rest = r
	} else {
		return "", "", "", false
	}
	if idRaw, rest2, k := ParseDigits(rest); !k {
		return "", "", "", false
	} else {
		id, rest = idRaw, rest2
	}
	if l, r2, k2 := CutToken(rest, "withdrawn by"); k2 && l == "" {
		rest = r2
	} else if l, r2, k2 := CutToken(rest, "retirée par"); k2 && l == "" {
		rest = r2
	} else {
		return "", "", "", false
	}
	q, r3, k3 := ParseActorColonRest(rest)
	if !k3 {
		return "", "", "", false
	}
	return id, q, r3, true
}

// ParseQuestionClosedLine parses the question-closed prose (EN and FR).
func ParseQuestionClosedLine(s string) (id, actor string, ok bool) {
	rest, k := CutLit(s, "Question #")
	if !k {
		return "", "", false
	}
	if idRaw, rest2, k2 := ParseDigits(rest); !k2 {
		return "", "", false
	} else {
		id, rest = idRaw, rest2
	}
	if l, r2, k2 := CutToken(rest, "closed by"); k2 && l == "" {
		rest = r2
	} else if l, r2, k2 := CutToken(rest, "close par"); k2 && l == "" {
		rest = r2
	} else {
		return "", "", false
	}
	i := strings.IndexByte(rest, ':')
	if i < 0 {
		return "", "", false
	}
	actor = TrimProse(rest[:i])
	if actor == "" {
		return "", "", false
	}
	return id, actor, true
}

// ParseMandateLine parses the mandate-transfer prose (EN and FR).
func ParseMandateLine(s string) (string, bool) {
	rest := ""
	if r, k := CutLit(s, "Mandate:"); k {
		rest = r
	} else if r, k := CutLit(s, "Mandat"); k {
		r = strings.TrimLeft(r, " \t")
		if !strings.HasPrefix(r, ":") {
			return "", false
		}
		rest = strings.TrimLeft(r[1:], " \t")
	} else {
		return "", false
	}
	for _, tok := range []string{"now speaks for", "parle désormais"} {
		if i := StandaloneIndex(rest, tok); i > 0 {
			if actor := TrimProse(rest[:i]); actor != "" {
				return actor, true
			}
		}
	}
	return "", false
}

func cutWakeHead(s string) (string, string, bool) {
	r := TrimProse(s)
	r = strings.TrimPrefix(r, "⏰")
	r = strings.TrimLeft(r, " \t")
	if strings.HasPrefix(r, "Wake-up") {
		r = r[len("Wake-up"):]
	} else if strings.HasPrefix(r, "Wakeup") {
		r = r[len("Wakeup"):]
	} else {
		return "", "", false
	}
	r = strings.TrimLeft(r, " \t")
	r = strings.TrimPrefix(r, "#")
	n, rest, k := ParseDigits(r)
	if !k {
		return "", "", false
	}
	return n, rest, true
}

// ParseWakeSetLine parses the wake-set prose.
func ParseWakeSetLine(s string) (n, actor, text, cadence string, ok bool) {
	n, rest, k := cutWakeHead(s)
	if !k {
		return "", "", "", "", false
	}
	rest, k = CutLit(rest, "set by")
	if !k {
		return "", "", "", "", false
	}
	i := strings.IndexByte(rest, ':')
	if i < 0 {
		return "", "", "", "", false
	}
	actor = TrimProse(rest[:i])
	_, afterColon, k := ParseActorColonRest(rest)
	if !k || actor == "" {
		return "", "", "", "", false
	}
	text, cadence, k = CutToken(afterColon, "—")
	if !k || text == "" || cadence == "" {
		return "", "", "", "", false
	}
	return n, actor, text, cadence, true
}

// ParseWakeStopLine parses the wake-stopped prose.
func ParseWakeStopLine(s string) (n, reason string, ok bool) {
	n, rest, k := cutWakeHead(s)
	if !k {
		return "", "", false
	}
	rest, k = CutLit(rest, "stopped")
	if !k {
		return "", "", false
	}
	r := strings.TrimLeft(rest, " \t")
	if strings.HasPrefix(r, ":") {
		reason = strings.TrimSuffix(TrimProse(r[1:]), ".")
	} else if strings.HasPrefix(r, "(") {
		t := r[1:]
		j := strings.IndexByte(t, ')')
		if j < 0 || TrimProse(t[j+1:]) != "" && TrimProse(t[j+1:]) != "." {
			return "", "", false
		}
		reason = TrimProse(t[:j])
	} else {
		return "", "", false
	}
	if reason == "" {
		return "", "", false
	}
	return n, reason, true
}

// ParseWakeWithdrawnLine parses the wake-withdrawn prose: the former form
// without an author and the current form naming who withdrew the wake-up.
func ParseWakeWithdrawnLine(s string) (n, actor string, ok bool) {
	rest, k := CutLit(s, "Wakeup #")
	if !k {
		return "", "", false
	}
	n, rest, k = ParseDigits(rest)
	if !k {
		return "", "", false
	}
	r := TrimProse(rest)
	if r == "withdrawn" || r == "withdrawn." {
		return n, "", true
	}
	if strings.HasPrefix(r, "withdrawn by ") {
		actor = TrimProse(strings.TrimSuffix(TrimProse(r[len("withdrawn by "):]), "."))
		if actor != "" {
			return n, actor, true
		}
	}
	return "", "", false
}

// ParseWakeOccLine parses the wake-occurrence prose.
func ParseWakeOccLine(s string) (n, text string, ok bool) {
	n, rest, k := cutWakeHead(s)
	if !k || !strings.HasPrefix(rest, ":") {
		return "", "", false
	}
	text, _, k = CutToken(rest[1:], "—")
	if !k || text == "" {
		return "", "", false
	}
	return n, text, true
}
