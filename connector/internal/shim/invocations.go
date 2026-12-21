package shim

// The detection of `odea` invocations in a Bash command, and the refusal of
// a write run by a sub-agent (extracted from bash.go — this file decides,
// the other analyzes the structure of the script).

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// SubagentReason: the reason for the refusal.
const SubagentReason = "Odea: refused — a subagent does not write on Odea: " +
	"\"odea %s\" would speak on behalf of the main agent. Report back to your " +
	"main agent, who will write itself; reading remains allowed (odea threads, thread, read, " +
	"requests, help…)."

const command = "odea"

var (
	rePython = regexp.MustCompile(`^python[0-9.]*$`)
	shells   = map[string]bool{"sh": true, "bash": true, "dash": true, "zsh": true, "ksh": true, "mksh": true, "ash": true}
)

var reFold = regexp.MustCompile(`(?:^|[\s;&|()])(?:[^\s;&|()]*/)?odea((?:[ \t]+[^\s;&|()<>]+)*)`)

func fallbackInvocations(text string) [][]string {
	var res [][]string
	for _, m := range reFold.FindAllStringSubmatch(text, -1) {
		res = append(res, strings.Fields(m[1]))
	}
	return res
}

// AgoraInvocations follows `invocations_agora`: the calls to the `odea`
// command in a Bash command, the list of their arguments.
func AgoraInvocations(cmd string, depth int) [][]string {
	if depth > 3 || !strings.Contains(cmd, "odea") {
		return nil
	}
	text := withoutHeredocBodies(cmd)
	text = strings.NewReplacer("\\\n", " ").Replace(text)
	text = strings.ReplaceAll(text, "\n", " ; ")
	text = strings.ReplaceAll(text, "$(", " ; ")
	text = strings.ReplaceAll(text, "`", " ; ")
	tokens, err := Shlex(text)
	if err != nil {
		return fallbackInvocations(text)
	}
	var res [][]string
	for _, words := range simpleCommands(tokens) {
		prog, rest, ok := program(words)
		if !ok {
			continue
		}
		name := basename(prog)
		switch {
		case name == command:
			res = append(res, rest)
		case rePython.MatchString(name):
			if script, args := pythonScript(rest); script != "" && basename(script) == command {
				res = append(res, args)
			}
		case shells[name]:
			if script, ok := shellScript(rest); ok && script != "" {
				res = append(res, AgoraInvocations(script, depth+1)...)
			}
		case name == "eval":
			res = append(res, AgoraInvocations(strings.Join(rest, " "), depth+1)...)
		}
	}
	return res
}

// AgoraSubcommand follows `sous_commande_agora`: the command of an `odea`
// call; "" for help or an unknown option.
func AgoraSubcommand(argv []string) string {
	for _, a := range argv {
		if a == "-h" || a == "--help" {
			return ""
		}
	}
	for i := 0; i < len(argv); {
		a := argv[i]
		if a == "-s" || a == "--session" {
			i += 2
			continue
		}
		if a == "--json" || strings.HasPrefix(a, "--session=") {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			return ""
		}
		return a
	}
	return ""
}

type subagentToolInput struct {
	Command string `json:"command"`
}

type subagentInput struct {
	AgentID   any               `json:"agent_id"`
	ToolName  string            `json:"tool_name"`
	ToolInput subagentToolInput `json:"tool_input"`
}

func isTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case int64:
		return x != 0
	case int:
		return x != 0
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	}
	return true
}

func subagentRefusal(in subagentInput, isWrite func(argv []string, name string) bool) string {
	if !isTruthy(in.AgentID) || in.ToolName != "Bash" {
		return ""
	}
	cmd := in.ToolInput.Command
	if cmd == "" || !strings.Contains(cmd, command) {
		return ""
	}
	for _, argv := range AgoraInvocations(cmd, 0) {
		if name := AgoraSubcommand(argv); name != "" && isWrite(argv, name) {
			return strings.Replace(SubagentReason, "%s", name, 1)
		}
	}
	return ""
}

// SubagentRefusalBytes follows `refus_sous_agent`: the reason for the refusal if
// a SUB-AGENT (`agent_id` in the raw hook JSON) runs a writing `odea` command;
// "" otherwise. `isWrite(argv, nom)` judges the whole call (`odea bloc
// lire` reads, `odea bloc ajouter` writes). A UTF-8 byte order mark at the head
// (a file written on Windows) is ignored.
func SubagentRefusalBytes(raw []byte, isWrite func(argv []string, name string) bool) string {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(raw)) == 0 {
		return ""
	}
	var in subagentInput
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	return subagentRefusal(in, isWrite)
}
