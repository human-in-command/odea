package gemini

// A prompt fits within the system limit (maxPrompt), and what does not fit is
// never lost silently.
//
//   - The first prompt (the welcome, then the instruction): beyond the limit, the
//     short welcome sheet replaces the welcome sheet; further beyond, the brief is
//     cut and ends with a pointer ("[… brief coupé : la suite au msg N du fil F]"
//     when the brief is posted in the thread, otherwise "[… brief coupé : agora
//     lire F]"). The choice is written to the machine log.
//   - A batch of messages: whole messages, in order, as long as they fit; the rest
//     waits for the next turn (the agentDelivery queue). A single message longer
//     than the limit goes out cut, and the cut states its number and the command
//     that re-reads it in full.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"odea/connector/internal/tools/turnspine"
)

// maxPrompt: the limit of a prompt, according to the machine's system. On Windows,
// 20,000 characters; elsewhere, 120,000 bytes. What exceeds it does not go out
// silently cut: the first prompt and the batches of messages are bounded before.
func maxPrompt(goos string) int {
	if goos == "windows" {
		return 20_000
	}
	return 120_000
}

// promptSize: the measure of a text with respect to maxPrompt — characters on
// Windows, bytes elsewhere.
func promptSize(text, goos string) int {
	if goos == "windows" {
		return utf8.RuneCountInString(text)
	}
	return len(text)
}

// promptUnit: the unit of promptSize, for the log.
func promptUnit(goos string) string {
	if goos == "windows" {
		return "car."
	}
	return "bytes"
}

// startThatHolds: the longest start of `texte` that measures `n` at most
// (promptSize), cut between two characters; "" if n <= 0.
func startThatHolds(text string, n int, goos string) string {
	if n <= 0 {
		return ""
	}
	if promptSize(text, goos) <= n {
		return text
	}
	if goos == "windows" {
		return string([]rune(text)[:n])
	}
	i := n
	for i > 0 && !utf8.RuneStart(text[i]) {
		i--
	}
	return text[:i]
}

// WireWelcomeSheet: contract.WelcomeSheetByConnector.
func (a *Agent) WireWelcomeSheet(read func(sid int64, short bool) (string, error)) {
	a.mu.Lock()
	a.sheet = read
	a.mu.Unlock()
}

// shortSheet: the short welcome sheet of the session, "" if it cannot be read
// (logged).
func (a *Agent) shortSheet(sid int64) string {
	a.mu.Lock()
	read := a.sheet
	a.mu.Unlock()
	if read == nil || sid <= 0 {
		return ""
	}
	t, err := read(sid, true)
	if err != nil {
		a.journal("session %d: short sheet unreachable (%v)", sid, err)
		return ""
	}
	return strings.TrimSpace(t)
}

// resendBrief: the end of a cut brief — where to read the rest.
func resendBrief(thread, briefMsg int64) string {
	switch {
	case thread > 0 && briefMsg > 0:
		return fmt.Sprintf("[… brief truncated: rest in msg %d of thread %d]", briefMsg, thread)
	case thread > 0:
		return fmt.Sprintf("[… brief truncated: odea read %d]", thread)
	}
	return "[… brief truncated: odea threads, then odea read <thread>]"
}

// firstPrompt (pure): fits welcome + instruction within the OS prompt limit.
func firstPrompt(welcome string, short func() string, instruction, resend, goos string) (string, string) {
	return turnspine.FirstPrompt(welcome, short, instruction, resend, goos)
}

// batchHeader: the line that opens the prompt of a batch of messages.
func batchHeader(name string) string {
	return fmt.Sprintf("Odea — message(s) for this conversation; your odea commands "+
		"already target it (ODEA_SESSION_ID), otherwise: odea -s %s <command>.", name)
}

// batchBudget: the room for the messages of a batch in the prompt — the limit, minus
// the longest header (a 20-character name: a code, or a session number) and its
// separator.
func batchBudget(goos string) int {
	return maxPrompt(goos) - promptSize(batchHeader(strings.Repeat("0", 20))+"\n\n", goos)
}

// batchThatFits (pure): the start of `file` that fits within `budget` (whole
// messages, in order, joined by a blank line), and the rest. The first message,
// alone longer than the budget, goes out cut (cutMessage). `note`: what was cut
// or put off, for the log ("": nothing).
func batchThatFits(file []entry, budget int, goos string) (batch, rest []entry, note string) {
	if len(file) == 0 {
		return nil, nil, ""
	}
	if promptSize(file[0].text, goos) > budget {
		e := cutMessage(file[0], budget, goos)
		note = fmt.Sprintf("message %s of %d %s > budget %d: truncated", orNotice(e.id),
			promptSize(file[0].text, goos), promptUnit(goos), budget)
		batch, rest = []entry{e}, file[1:]
	} else {
		total, n := 0, 0
		for n < len(file) {
			t := promptSize(file[n].text, goos)
			if n > 0 {
				t += 2
			}
			if total+t > budget {
				break
			}
			total += t
			n++
		}
		batch, rest = file[:n], file[n:]
	}
	if len(rest) > 0 {
		if note != "" {
			note += " ; "
		}
		note += fmt.Sprintf("%d message(s) deferred to next turn (limit %d %s)", len(rest), maxPrompt(goos), promptUnit(goos))
	}
	return append([]entry(nil), batch...), append([]entry(nil), rest...), note
}

// orNotice: the number of a message, or "(avis)" for a connector notice.
func orNotice(id string) string {
	if id == "" {
		return "(avis)"
	}
	return id
}

// cutMessage (pure): a message held within `budget`, its end replaced by the
// mark that states its number, what remains of it and the command that re-reads it
// in full (`odea lire <fil> --depuis <n-1> -n 1`: `--depuis` reads after).
func cutMessage(e entry, budget int, goos string) entry {
	total := len([]rune(e.text))
	mark := func(n int) string {
		read := "odea read <thread>"
		if id, err := strconv.ParseInt(e.id, 10, 64); err == nil && id > 0 && e.thread != "" {
			read = fmt.Sprintf("odea read %s --since %d -n 1", e.thread, id-1)
		}
		if e.id == "" {
			return fmt.Sprintf("\n[… notice truncated at %d of %d chars]", n, total)
		}
		return fmt.Sprintf("\n[… msg %s truncated at %d of %d chars: `%s`]", e.id, n, total, read)
	}
	// The mark carries the number of characters kept: its largest length (that of the
	// total) is enough for the room.
	start := startThatHolds(e.text, budget-promptSize(mark(total), goos), goos)
	return entry{id: e.id, thread: e.thread, text: start + mark(len([]rune(start)))}
}
