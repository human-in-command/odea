package eventlegacy

import "strings"

// ParseOpenedLine parses spawn opens and "with/for participant list" opens.
func ParseOpenedLine(s string) (actor string, launch, outside bool, withList string, ok bool) {
	rest, k := CutLitAny(s, "Thread opened by", "Fil ouvert par")
	if !k {
		return "", false, false, "", false
	}
	r := TrimProse(rest)
	for _, suf := range []string{"(via UI)", "(par l'interface)"} {
		if t := CutEndLit(r, suf); t != r && t != "" {
			return t, false, false, "", true
		}
	}
	for _, suf := range []string{"to spawn a session", "pour lancer une session"} {
		if t := CutEndLit(r, suf); t != r && t != "" {
			return t, true, false, "", true
		}
	}
	best, kw := -1, ""
	for _, tok := range []string{"with", "for", "avec", "pour"} {
		if i := StandaloneIndex(r, tok); i >= 0 && (best < 0 || i < best) {
			best, kw = i, tok
		}
	}
	if best < 0 {
		return "", false, false, "", false
	}
	actor = TrimProse(r[:best])
	withList = TrimProse(r[best+len(kw):])
	if actor == "" || withList == "" {
		return "", false, false, "", false
	}
	return actor, false, kw == "for" || kw == "pour", withList, true
}

// ParseGoalLine parses the full thread-goal prose (EN and FR).
func ParseGoalLine(s string) (actor, goal, previous string, ok bool) {
	rest, k := CutLitAny(s, "Thread goal", "But du fil")
	if !k {
		return "", "", "", false
	}
	w, rest := TakeWord(rest)
	if w != "set" && w != "replaced" && w != "reconfirmed" &&
		w != "posé" && w != "remplacé" && w != "reconfirmé" {
		return "", "", "", false
	}
	if r2, k := CutLit(rest, "by"); k {
		rest = r2
	} else if r2, k := CutLit(rest, "par"); k {
		rest = r2
	} else {
		return "", "", "", false
	}
	i := ColonQuoteIndex(rest)
	if i < 0 {
		return "", "", "", false
	}
	actor = TrimProse(rest[:i])
	goal, tail, k := ParseQuotedSpan(strings.TrimLeft(rest[i+1:], " \t"))
	if !k || actor == "" {
		return "", "", "", false
	}
	t := TrimProse(tail)
	if strings.HasPrefix(t, "(previous:") || strings.HasPrefix(t, "(précédent") {
		lit := "(previous:"
		if strings.HasPrefix(t, "(précédent") {
			lit = "(précédent"
		}
		inner := strings.TrimLeft(t[len(lit):], " \t:")
		pv, tail2, k2 := ParseQuotedSpan(inner)
		if !k2 || TrimProse(tail2) != ")" {
			return "", "", "", false
		}
		previous = pv
	} else if t != "" {
		return "", "", "", false
	}
	return actor, goal, previous, true
}

// ParseClosedLine parses "closed by" prose (EN and FR), keeping the optional not-its-creator marker and conclusion.
func ParseClosedLine(s string) (actor, conclusion string, ok bool) {
	rest := ""
	for _, p := range []string{"Thread closed by", "Closed by", "Fil fermé par", "Fermé par"} {
		if r, k := CutLit(s, p); k {
			rest = r
			break
		}
	}
	if rest == "" {
		return "", "", false
	}
	r := TrimProse(rest)
	if i := strings.Index(r, "Conclusion"); i >= 2 && isSpaceByte(r[i-1]) && r[i-2] == '.' {
		after := strings.TrimLeft(r[i+len("Conclusion"):], " \t")
		if !strings.HasPrefix(after, ":") {
			return "", "", false
		}
		conclusion = TrimProse(after[1:])
		if conclusion == "" {
			return "", "", false
		}
		r = TrimProse(r[:i-2])
	}
	for _, lit := range []string{", not its creator", ", pas son créateur"} {
		if i := strings.Index(r, lit); i >= 0 {
			tail := TrimProse(r[i+len(lit):])
			if tail != "" && (!strings.HasPrefix(tail, "(") || !strings.HasSuffix(tail, ")") || len(tail) < 3) {
				return "", "", false
			}
			r = TrimProse(r[:i])
		}
	}
	if r == "" {
		return "", "", false
	}
	return r, conclusion, true
}

// ParseClosedShortLine parses "X closed the thread" (EN) and its FR twin.
func ParseClosedShortLine(s string) (string, bool) {
	s = strings.TrimSuffix(TrimProse(s), ".")
	for _, tok := range []string{"closed the thread", "a fermé le fil"} {
		if left, right, k := CutToken(s, tok); k && left != "" {
			if r := TrimProse(right); r == "" || r == "." {
				return left, true
			}
		}
	}
	return "", false
}

// ParseClosedColdDays extracts the inactivity day count from a cold-close line.
func ParseClosedColdDays(s string) (string, bool) {
	pairs := [][2]string{{"no message for", "d"}, {"aucun message depuis", "j"}}
	for _, p := range pairs {
		if _, rest, k := CutToken(s, p[0]); k {
			if digits, rest2, k2 := ParseDigits(rest); k2 {
				if w, _ := TakeWord(rest2); w != "" && w[0] == p[1][0] {
					return digits, true
				}
			}
		}
	}
	return "", false
}

// ParseReopenedLine parses the reopen prose (EN and FR).
func ParseReopenedLine(s string) (actor, reason string, ok bool) {
	if r, k := CutLit(s, "Thread reopened by"); k {
		return ParseActorColonRest(r)
	}
	if r, k := CutLit(s, "Fil rouvert par"); k {
		return ParseActorColonRest(r)
	}
	if r, k := CutLit(s, "Thread reopened:"); k && TrimProse(r) != "" {
		return "", TrimProse(r), true
	}
	return "", "", false
}

// ParseRenamedThreadLine parses the thread-rename prose (EN and FR).
func ParseRenamedThreadLine(s string) (actor, oldTitle, newTitle string, ok bool) {
	rest, k := CutLitAny(s, "Thread renamed by", "Fil renommé par")
	if !k {
		return "", "", "", false
	}
	i := ColonQuoteIndex(rest)
	if i < 0 {
		return "", "", "", false
	}
	actor = TrimProse(rest[:i])
	oldTitle, tail, k := ParseQuotedSpan(strings.TrimLeft(rest[i+1:], " \t"))
	if !k || actor == "" {
		return "", "", "", false
	}
	t := strings.TrimLeft(tail, " \t")
	if strings.HasPrefix(t, "->") {
		t = t[2:]
	} else if strings.HasPrefix(t, "→") {
		t = t[len("→"):]
	} else {
		return "", "", "", false
	}
	newTitle, tail2, k := ParseQuotedSpan(t)
	if !k || TrimProse(tail2) != "" {
		return "", "", "", false
	}
	return actor, oldTitle, newTitle, true
}

// ParseRenamedSessionLine parses the session-role rename prose (EN and FR).
func ParseRenamedSessionLine(s string) (session, role, actor string, ok bool) {
	left, rest, k := CutTokenAny(s, "renamed", "renommée", "renommé")
	if !k || !strings.HasPrefix(rest, "\"") && !strings.HasPrefix(rest, "«") {
		return "", "", "", false
	}
	if _, tail0, k0 := ParseQuotedSpan(rest); k0 {
		t := strings.TrimLeft(tail0, " \t")
		if strings.HasPrefix(t, "->") {
			rest = strings.TrimLeft(t[2:], " \t")
		} else if strings.HasPrefix(t, "→") {
			rest = strings.TrimLeft(t[len("→"):], " \t")
		}
	}
	if !strings.HasPrefix(rest, "\"") && !strings.HasPrefix(rest, "«") {
		return "", "", "", false
	}
	role, tail, k := ParseQuotedSpan(rest)
	if !k || left == "" {
		return "", "", "", false
	}
	l, r, k := CutToken(tail, "by")
	if !k || l != "" {
		l, r, k = CutToken(tail, "par")
	}
	if !k || l != "" || TrimProse(r) == "" {
		return "", "", "", false
	}
	return left, role, TrimProse(r), true
}

// ParseJoinedLine parses "X joined the thread" (EN) and its FR twin.
func ParseJoinedLine(s string) (string, bool) {
	s = strings.TrimSuffix(TrimProse(s), ".")
	for _, tok := range []string{"joined the thread", "a rejoint le fil"} {
		if left, right, k := CutToken(s, tok); k && left != "" {
			if r := TrimProse(right); r == "" || r == "." {
				return left, true
			}
		}
	}
	return "", false
}

// ParseInvitedByLine parses the invite prose (EN and FR), dropping optional suffixes.
func ParseInvitedByLine(s string) (invitee, inviter string, ok bool) {
	invitee, rest, k := CutTokenAny(s, "invited by", "invitée par", "invité par")
	if !k {
		return "", "", false
	}
	q := TrimProse(rest)
	for _, pend := range []string{" — pending:", " — en attente"} {
		if i := strings.Index(q, pend); i >= 0 {
			q = TrimProse(q[:i])
		}
	}
	q = CutEndLit(q, "(without history)")
	q = CutEndLit(q, "(sans historique)")
	q = CutEndLit(q, "(via UI)")
	q = CutEndLit(q, "(par l'interface)")
	inviter = TrimProse(q)
	if inviter == "" {
		return "", "", false
	}
	return invitee, inviter, true
}

// ParseInvitedSpawnLine parses the spawned-session join prose.
func ParseInvitedSpawnLine(s string) (invitee, inviter string, ok bool) {
	invitee, rest, k := CutToken(s, "joined:")
	if !k {
		return "", "", false
	}
	rest, k = CutLit(rest, "session spawned by")
	if !k {
		return "", "", false
	}
	q := CutEndLit(TrimProse(rest), "(without history)")
	inviter = TrimProse(q)
	if inviter == "" {
		return "", "", false
	}
	return invitee, inviter, true
}

// ParseInvitedAccLine parses the pending-invitation join prose.
func ParseInvitedAccLine(s string) (invitee, inviter string, ok bool) {
	invitee, rest, k := CutToken(s, "joined:")
	if !k {
		return "", "", false
	}
	rest, k = CutLit(rest, "invitation from")
	if !k || StandaloneIndex(rest, "pending since") < 0 {
		return "", "", false
	}
	inviter = CutEndLit(TrimProse(rest[:StandaloneIndex(rest, "pending since")]), "(via UI)")
	if TrimProse(inviter) == "" {
		return "", "", false
	}
	return invitee, TrimProse(inviter), true
}

// ParseInvitedExpLine parses the expired-invitation prose.
func ParseInvitedExpLine(s string) (invitee, inviter string, ok bool) {
	rest, k := CutLit(s, "Invitation of")
	if !k {
		return "", "", false
	}
	invitee, rest, k = CutToken(rest, "by")
	if !k {
		return "", "", false
	}
	i := StandaloneIndex(rest, "expired")
	if i < 0 {
		return "", "", false
	}
	inviter = CutEndLit(TrimProse(rest[:i]), "(via UI)")
	if invitee == "" || TrimProse(inviter) == "" {
		return "", "", false
	}
	return invitee, TrimProse(inviter), true
}

// ParseLeftLine parses the thread-departure prose (EN and FR).
func ParseLeftLine(s string) (actor, reason string, ok bool) {
	s = strings.TrimSuffix(TrimProse(s), ".")
	actor, right, k := CutTokenAny(s, "left the thread", "a quitté le fil")
	if !k {
		return "", "", false
	}
	r := TrimProse(right)
	if r == "" {
		return actor, "", true
	}
	if !strings.HasPrefix(r, "—") {
		return "", "", false
	}
	r = strings.TrimLeft(r[len("—"):], " \t")
	if strings.HasPrefix(r, "reason:") {
		reason = TrimProse(r[len("reason:"):])
	} else if strings.HasPrefix(r, "motif") {
		t := strings.TrimLeft(r[len("motif"):], " \t")
		if !strings.HasPrefix(t, ":") {
			return "", "", false
		}
		reason = TrimProse(t[1:])
	} else {
		return "", "", false
	}
	if reason == "" {
		return "", "", false
	}
	return actor, strings.TrimSuffix(reason, "."), true
}

// ParseRemovedGoLine parses "X removed Y from the thread".
func ParseRemovedGoLine(s string) (actor, removed string, ok bool) {
	s = strings.TrimSuffix(TrimProse(s), ".")
	actor, rest, k := CutToken(s, "removed")
	if !k {
		return "", "", false
	}
	removed, right, k := CutToken(rest, "from the thread")
	if !k {
		return "", "", false
	}
	if r := TrimProse(right); (r == "" || r == ".") && actor != "" && removed != "" {
		return actor, removed, true
	}
	return "", "", false
}

// ParseRemovedForeignLine parses the removed-from-thread prose (EN and FR).
func ParseRemovedForeignLine(s string) (removed, actor string, ok bool) {
	removed, rest, k := CutTokenAny(s, "removed from thread by", "retirée du fil par", "retiré du fil par")
	if !k {
		return "", "", false
	}
	rest = strings.TrimLeft(rest, " \t")
	for _, lead := range []string{"creator ", "le créateur "} {
		if strings.HasPrefix(rest, lead) {
			rest = rest[len(lead):]
			break
		}
	}
	q := TrimProse(rest)
	if i := strings.IndexByte(q, ';'); i >= 0 {
		q = TrimProse(q[:i])
	}
	q = CutEndLit(q, "(via UI)")
	q = CutEndLit(q, "(par l'interface)")
	actor = TrimProse(q)
	if removed == "" || actor == "" {
		return "", "", false
	}
	return removed, actor, true
}

// ParseRemovedSysLine parses the session-ended departure prose.
func ParseRemovedSysLine(s string) (string, bool) {
	removed, rest, k := CutToken(s, "left the thread:")
	if !k {
		return "", false
	}
	if _, k := CutLit(rest, "session ended"); k && removed != "" {
		return removed, true
	}
	return "", false
}

// ParseGatewaySoonSpan extracts the delay of an expiring guest gateway.
func ParseGatewaySoonSpan(s string) (string, bool) {
	i := strings.Index(s, "expires in")
	if i < 0 {
		return "", false
	}
	rest := strings.TrimLeft(s[i+len("expires in"):], " \t")
	if rest == "" {
		return "", false
	}
	end := len(rest)
	if j := strings.IndexByte(rest, '.'); j >= 0 {
		end = j
	}
	if j := strings.IndexByte(rest, '('); j >= 0 && j < end {
		end = j
	}
	if rest[:end] == "" {
		return "", false
	}
	return rest[:end], true
}

// ParseLaunchReqLine parses the spawn-request prose (EN and FR).
func ParseLaunchReqLine(s string) (actor, role string, ok bool) {
	rest, k := CutLitAny(s, "Spawn requested by", "Lancement demandé par")
	if !k {
		return "", "", false
	}
	i := strings.IndexByte(rest, ':')
	if i < 0 {
		return "", "", false
	}
	actor = TrimProse(rest[:i])
	r := rest[i+1:]
	if j := strings.Index(r, "role \""); j >= 0 {
		after := r[j+len("role \""):]
		if e := strings.IndexByte(after, '"'); e > 0 {
			return actor, after[:e], true
		}
	}
	if j := strings.Index(r, "rôle"); j >= 0 {
		if in, _, k := ParseQuotedSpan(strings.TrimLeft(r[j+len("rôle"):], " \t")); k {
			return actor, in, true
		}
	}
	return "", "", false
}

// ParseLaunchDoneMachine parses the spawn-done prose (EN and FR).
func ParseLaunchDoneMachine(s string) (string, bool) {
	rest, k := CutLitAny(s, "Session spawned on", "Session lancée sur")
	if !k {
		return "", false
	}
	w, _ := TakeWord(rest)
	if i := strings.IndexByte(w, '('); i >= 0 {
		w = w[:i]
	}
	return w, w != ""
}

// ParseLaunchFailLine parses the spawn-failure prose (EN and FR).
func ParseLaunchFailLine(s string) (machine, reason string, ok bool) {
	rest, k := CutLitAny(s, "Spawn #", "Lancement #")
	if !k {
		return "", "", false
	}
	if _, digitsRest, k2 := ParseDigits(rest); !k2 {
		return "", "", false
	} else {
		rest = digitsRest
	}
	if r2, k3 := CutLit(rest, "failed"); k3 {
		rest = r2
	} else if r3, k4 := CutLit(rest, "échoué"); k4 {
		rest = r3
	} else {
		return "", "", false
	}
	before, after, found := strings.Cut(rest, ":")
	if !found {
		return "", "", false
	}
	for _, lead := range []string{"on", "sur"} {
		if r3, k3 := CutLit(before, lead); k3 {
			if w, _ := TakeWord(r3); w != "" {
				machine = w
				break
			}
		}
	}
	reason = strings.TrimSuffix(TrimProse(after), ".")
	if reason == "" {
		return "", "", false
	}
	return machine, reason, true
}

// ParseEndReqLine parses the termination-request prose.
func ParseEndReqLine(s string) (actor, session string, ok bool) {
	rest, k := CutLit(s, "Termination requested by")
	if !k {
		return "", "", false
	}
	actor, r, k := CutToken(rest, "for session")
	if !k {
		return "", "", false
	}
	i := strings.Index(r, "(action #")
	if i < 0 {
		return "", "", false
	}
	session = TrimProse(r[:i])
	if actor == "" || session == "" {
		return "", "", false
	}
	return actor, session, true
}

// ParseEndDoneSession parses the termination-done prose.
func ParseEndDoneSession(s string) (string, bool) {
	rest, k := CutLit(s, "Session")
	if !k {
		return "", false
	}
	session, _, k := CutToken(rest, "terminated from Odea")
	return session, k && session != ""
}

// ParseEndFailLine parses the termination-failure prose.
func ParseEndFailLine(s string) (session, reason string, ok bool) {
	rest, k := CutLit(s, "Termination of session")
	if !k {
		return "", "", false
	}
	session, r, k := CutToken(rest, "failed:")
	if !k {
		return "", "", false
	}
	i := strings.Index(r, "(action #")
	if i < 0 {
		return "", "", false
	}
	reason = TrimProse(r[:i])
	if session == "" || reason == "" {
		return "", "", false
	}
	return session, reason, true
}
