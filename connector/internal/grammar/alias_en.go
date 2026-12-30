package grammar

// EnglishAliases: the English synonyms accepted besides the canonical names of
// the files of `connector/grammar/`.
var EnglishAliases = map[string]string{
	"send":         "write",
	"me":           "whoami",
	"stop":         "terminate",
	"alarm":        "wake",
	"remind":       "wake",
	"docs":         "documents",
	"upload":       "deposit",
	"repos":        "projects",
	"repositories": "projects",
}

var OptionHints = map[string]map[string]string{
	"read": {
		"--from": "--since <m>", "--after": "--since <m>",
		"--limit": "-n <count>", "--last": "-n <count>", "--max": "-n <count>", "--count": "-n <count>",
	},
	"file": {
		"--output": "--to <path>", "--out": "--to <path>", "-o": "--to <path>", "--dest": "--to <path>",
		"--destination": "--to <path>", "--dir": "--to <path>", "--folder": "--to <path>", "--path": "--to <path>",
		"--overwrite": "--force",
	},
	"write": {
		"--reply": "--reply-to <m>", "--in-reply-to": "--reply-to <m>",
		"--attach": "--file <path>", "--attachment": "--file <path>",
		"--message": textOnStandardInput, "--text": textOnStandardInput, "--body": textOnStandardInput,
	},
	"wake": {
		"--on": "--at <date>", "--date": "--at <date>", "--time": "--to <HH:MM>",
		"--repeat": "--every <duration>", "--interval": "--every <duration>", "--days": "--each <days>",
		"--end": "--until <date|duration>", "--count": "--times <n>", "--occurrences": "--times <n>",
		"--message": "the text follows the thread: odea wake <thread> <what to do> --in <duration>",
	},
	"search": {
		"--type": "--in <kind>", "--kind": "--in <kind>", "--where": "--in <kind>",
		"--in-thread": "--thread <n>", "--thread-id": "--thread <n>",
		"--limit": "-n <count>", "--max": "-n <count>", "--count": "-n <count>",
	},
	"close": {
		"--force": "--confirm", "--yes": "--confirm", "-y": "--confirm",
		"--reason": textAfterThread, "--message": textAfterThread, "--conclusion": textAfterThread,
	},
	"status": {
		"--note": "--result <line>", "--comment": "--result <line>",
	},
	"react": {
		"--delete": "--remove", "--unset": "--remove",
	},
}

const (
	textOnStandardInput = "the text goes on standard input: odea write <thread> <<'EOF' … EOF"
	textAfterThread     = "the conclusion follows the thread: odea close <thread> <conclusion>"
)

var CommandHints = map[string]string{
	"reply":   "odea write <thread> --reply-to <m> <<'EOF' … EOF",
	"answer":  "odea write <thread> <<'EOF' … EOF",
	"respond": "odea write <thread> <<'EOF' … EOF",
	"say":     "odea write <thread> <<'EOF' … EOF",
	"post":    "odea write <thread> <<'EOF' … EOF",
	"comment": "odea write <thread> <<'EOF' … EOF",
	"emoji":   "odea react <thread> <m> <reaction>",
	"like":    "odea react <thread> <m> <reaction>",
	"approve": "odea react <thread> <m> approved",
	"ls":      "odea threads",
	"create":  "odea open <subject> … [+ message]",
	"new":     "odea open <subject> … [+ message]",
}

// FormerNames: the names a command had before it was renamed. A call that still
// uses one is answered like the current name, so nothing breaks while the guides
// and the habits catch up.
var FormerNames = map[string]string{
	"depots": "projects",
}

// ResolveName returns the canonical name of a command of the embedded grammar
// (or `name` as is).
func ResolveName(name string) string {
	g, err := Embedded()
	if err != nil {
		return name
	}
	return g.Resolve(name)
}
