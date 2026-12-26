package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// ThreadRefLineMax bounds a line that names a thread, as BreadcrumbLineMax
// bounds a breadcrumb.
const ThreadRefLineMax = 200

// ThreadRefLine composes `<before>"<subject>" (thread #<id>)<after>` and
// shortens the subject, never the line: the quotes and the code always
// survive, so the reader keeps both the name of the thing and where to open
// it. The code stays whole — `thread #42` — so the web interface still turns
// it into a link.
func ThreadRefLine(before, subject string, threadID int64, after string) string {
	head := before + `"`
	tail := fmt.Sprintf(`" (thread #%d)%s`, threadID, after)
	room := ThreadRefLineMax - utf8.RuneCountInString(head) - utf8.RuneCountInString(tail)
	clean := strings.Join(strings.Fields(subject), " ")
	switch {
	case room <= 0:
		clean = ""
	case utf8.RuneCountInString(clean) > room:
		runes := []rune(clean)
		if room > 1 {
			clean = string(runes[:room-1]) + subjectEllipsis
		} else {
			clean = subjectEllipsis
		}
	}
	return head + clean + tail
}

func InvitationBreadcrumbLine(subject string, threadID int64, reason string) string {
	cleanReason := collapseSpaces(reason)
	if cleanReason == "" {
		return ThreadRefLine("Invited to ", subject, threadID, "")
	}
	const reasonPrefix = " — reason: "
	cleanSubject := collapseSpaces(subject)
	head := `Invited to "`
	mid := fmt.Sprintf(`" (thread #%d)%s`, threadID, reasonPrefix)
	avail := BreadcrumbLineMax - utf8.RuneCountInString(head) - utf8.RuneCountInString(mid)
	if avail <= 0 {
		return ThreadRefLine("Invited to ", subject, threadID, "")
	}
	subjLen := utf8.RuneCountInString(cleanSubject)
	reasonLen := utf8.RuneCountInString(cleanReason)
	if subjLen+reasonLen <= avail {
		return head + cleanSubject + mid + cleanReason
	}
	const minSubj = 24
	if subjLen > minSubj && reasonLen <= avail-minSubj {
		return head + shortenRunes(cleanSubject, avail-reasonLen) + mid + cleanReason
	}
	subjCap := min(subjLen, max(minSubj, avail/2))
	if reasonLen <= avail-subjCap {
		subjCap = avail - reasonLen
	}
	return head + shortenRunes(cleanSubject, subjCap) + mid + shortenRunes(cleanReason, avail-subjCap)
}
