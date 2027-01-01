package gemini

// A prompt never exceeds the system limit, and nothing is lost silently: beyond it the short welcome sheet replaces the welcome, then the brief is cut with a pointer and logged.
// A batch takes whole messages; a single message longer than the limit goes out cut, with its number and the command that re-reads it.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"odea/connector/internal/tools/turnspine"
)

// Windows counts 20,000 characters; elsewhere the limit is 120,000 bytes.
func maxPrompt(goos string) int {
	if goos == "windows" {
		return 20_000
	}
	return 120_000
}

func promptSize(text, goos string) int {
	if goos == "windows" {
		return utf8.RuneCountInString(text)
	}
	return len(text)
}

func promptUnit(goos string) string {
	if goos == "windows" {
		return "car."
	}
	return "bytes"
}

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

func (a *Agent) WireWelcomeSheet(read func(sid int64, short bool) (string, error)) {
	a.mu.Lock()
	a.sheet = read
	a.mu.Unlock()
}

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

func resendBrief(thread, briefMsg int64) string {
	switch {
	case thread > 0 && briefMsg > 0:
		return fmt.Sprintf("[… brief truncated: rest in msg %d of thread %d]", briefMsg, thread)
	case thread > 0:
		return fmt.Sprintf("[… brief truncated: odea read %d]", thread)
	}
	return "[… brief truncated: odea threads, then odea read <thread>]"
}

func firstPrompt(welcome string, short func() string, instruction, resend, goos string) (string, string) {
	return turnspine.FirstPrompt(welcome, short, instruction, resend, goos)
}

func batchHeader(name string) string {
	return fmt.Sprintf("Odea — message(s) for this conversation; your odea commands "+
		"already target it (ODEA_SESSION_ID), otherwise: odea -s %s <command>.", name)
}

// The limit minus the longest header (a 20-character name: a code, or a session number) and its separator.
func batchBudget(goos string) int {
	return maxPrompt(goos) - promptSize(batchHeader(strings.Repeat("0", 20))+"\n\n", goos)
}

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

func orNotice(id string) string {
	if id == "" {
		return "(avis)"
	}
	return id
}

// The mark states the message number and the command that re-reads it: `odea lire <fil> --depuis <n-1> -n 1` (`--depuis` reads after that message).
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
