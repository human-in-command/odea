package grammar

import (
	"errors"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

func canonicalFlag(opts map[string]*Opt, key string, equal bool, val string) (string, bool, string) {
	if opts[key] != nil {
		return key, equal, val
	}
	if alt := strings.ReplaceAll(key, "_", "-"); strings.HasPrefix(key, "--") && opts[alt] != nil {
		return alt, equal, val
	}
	if !equal && len(key) > 2 && key[0] == '-' && key[1] != '-' {
		if opt := opts[key[:2]]; opt != nil && opt.Type != TypeFlag {
			return key[:2], true, key[2:]
		}
	}
	return key, equal, val
}

func isIntWord(word string) bool {
	_, ok := pyInt(hashNumber(word))
	return ok
}

// hashNumber drops the # of a number written as `#14366`, the form Odea shows
// for threads and messages; only a # followed by an ASCII digit is dropped.
func hashNumber(raw string) string {
	if len(raw) > 1 && raw[0] == '#' && raw[1] >= '0' && raw[1] <= '9' {
		return raw[1:]
	}
	return raw
}

func completeStatusState(cmd *Command, read *commandWords) {
	if cmd.Name != "status" || len(read.positionals) != 1 {
		return
	}
	if _, ok := read.values["result"]; ok {
		read.positionals = append(read.positionals, "done")
	}
}

func durationChoice(raw string, choices []string) (string, bool) {
	wanted, ok := minutesOf(raw)
	if !ok {
		return "", false
	}
	found := ""
	for _, c := range choices {
		if cm, ok := minutesOf(c); ok && cm == wanted {
			if found != "" {
				return "", false
			}
			found = c
		}
	}
	return found, found != ""
}

var durationUnits = map[byte]int64{'m': 1, 'h': 60, 'd': 1440, 'w': 10080}

func minutesOf(text string) (int64, bool) {
	if len(text) < 2 || text[0] < '0' || text[0] > '9' {
		return 0, false
	}
	unit, ok := durationUnits[text[len(text)-1]]
	n, err := strconv.ParseInt(text[:len(text)-1], 10, 64)
	if !ok || err != nil {
		return 0, false
	}
	return n * unit, true
}

func choiceFix(err error, opt *Opt, raw string) error {
	var refusal *UsageError
	if errors.As(err, &refusal) && refusal.Code == apiv3.UsageNotAChoice {
		if eq, ok := durationChoice(raw, opt.Choices); ok {
			refusal.Fix = "use " + opt.last() + " " + eq
		}
	}
	return err
}

func withFix(err error, fix string) error {
	var refusal *UsageError
	if fix != "" && errors.As(err, &refusal) {
		refusal.Fix = fix
	}
	return err
}

func positionalFix(cmd string, words []string, err error) string {
	var refusal *UsageError
	if !errors.As(err, &refusal) {
		return ""
	}
	fixers := map[string]func([]string, *UsageError) string{
		"react": reactFix, "read": readFix, "write": writeFix, "status": statusFix,
		"close": closeFix, "wake": wakeFix, "wakes": wakesFix,
	}
	if fix, ok := fixers[cmd]; ok {
		return fix(words, refusal)
	}
	return ""
}

func readFix(words []string, refusal *UsageError) string {
	if refusal.Code == apiv3.UsageArgumentExtra && len(words) == 2 && isIntWord(words[1]) {
		return "odea read " + words[0] + " --since " + words[1]
	}
	return ""
}

func writeFix(words []string, refusal *UsageError) string {
	if refusal.Code == apiv3.UsageArgumentExtra && len(words) >= 2 {
		return "the text goes on standard input: odea write " + words[0] + " <<'EOF' … EOF"
	}
	return ""
}

func statusFix(words []string, refusal *UsageError) string {
	stateGiven := len(words) >= 1 && (words[0] == "done" || words[0] == "in_progress")
	switch {
	case refusal.Code == apiv3.UsageArgumentExtra && len(words) >= 3 && (words[1] == "done" || words[1] == "in_progress"):
		return "odea status " + words[0] + " " + words[1] + " --result \"" + strings.Join(words[2:], " ") + "\""
	case refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "message" && len(words) == 0:
		return "odea status <message> <state> [--result \"<line>\"]"
	case refusal.Code == apiv3.UsageNotAnInteger && refusal.Name == "message" && stateGiven:
		return "odea status <message> " + words[0] + " [--result \"<line>\"]"
	}
	return ""
}

func closeFix(words []string, refusal *UsageError) string {
	if refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "conclusion" && len(words) == 1 {
		return "odea close " + words[0] + " <conclusion, one line>"
	}
	return ""
}

func wakeFix(words []string, refusal *UsageError) string {
	if refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "thread" && len(words) == 0 {
		return "odea wake <thread> <what to do on waking> --in <duration>"
	}
	return ""
}

func wakesFix(words []string, refusal *UsageError) string {
	if refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "thread" && len(words) == 0 {
		return "odea wakes <thread>"
	}
	return ""
}

func reactFix(words []string, refusal *UsageError) string {
	switch {
	case refusal.Code == apiv3.UsageNotAnInteger && refusal.Name == "message" && len(words) == 3 &&
		isIntWord(words[2]) && !isIntWord(words[1]):
		return "odea react " + words[0] + " " + words[2] + " " + words[1]
	case refusal.Code == apiv3.UsageNotAnInteger && refusal.Name == "message" && len(words) == 2:
		return "odea react " + words[0] + " <message> " + words[1]
	case refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "message" && len(words) == 1:
		return "odea react " + words[0] + " <message> <reaction> (quote #N: an unquoted # starts a shell comment)"
	case refusal.Code == apiv3.UsageArgumentMissing && refusal.Name == "reaction" && len(words) == 2:
		return "odea react " + words[0] + " " + words[1] + " <reaction>"
	}
	return ""
}
