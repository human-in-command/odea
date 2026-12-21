package operations

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/cmdusage"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
)

// use is what Handle learns of a command while serving it, for the usage
// totals. command "": nothing to count (a ping, a signal, the help).
type use struct {
	command string
	session int64
	err     error
	slug    string // why it failed, when no Go error says it
}

// commandName: the canonical name of a command, or "unknown" — never the word
// typed.
func commandName(g *grammar.Grammar, name string) string {
	if c := g.Command(name); c != nil {
		return c.Name
	}
	return cmdusage.Unknown
}

// localGuardrails: the refusals the connector makes itself, on purpose.
var localGuardrails = map[string]bool{"stale_version": true, "existe": true, "retired": true}

func (u *use) outcome(code int) (outcome, slug string) {
	var rl *local.LocalRefusal
	var ra *api.Refusal
	var away *api.Unreachable
	switch {
	case code == grammar.OK:
		return cmdusage.OK, ""
	case u.slug == "excluded_tool":
		return cmdusage.Refused, u.slug
	case u.slug != "":
		return cmdusage.Error, u.slug
	case errors.As(u.err, &rl):
		if localGuardrails[rl.Code] {
			return cmdusage.Refused, rl.Code
		}
		return cmdusage.Error, rl.Code
	case errors.As(u.err, &ra):
		if ra.Code == http.StatusConflict || ra.Code == http.StatusForbidden {
			return cmdusage.Refused, ra.ErrorName
		}
		return cmdusage.Error, ra.ErrorName
	case errors.As(u.err, &away):
		return cmdusage.Error, "agora_unreachable"
	case u.err != nil:
		return cmdusage.Error, "connector_error"
	case code == grammar.USAGE:
		return cmdusage.Error, "usage"
	}
	return cmdusage.Error, "incomplete" // served, but not entirely
}

// count adds the command served to the usage totals; a failure here changes
// nothing to its answer.
func (sv *Service) count(u *use, code int, d time.Duration) {
	defer func() { _ = recover() }()
	if sv.Usage == nil || u.command == "" {
		return
	}
	outcome, slug := u.outcome(code)
	sv.Usage.Record(u.session, u.command, outcome, slug, d)
}

// UsageSignal is the signal by which the `odea` binary says it refused a
// command it could not read: those never reach Handle.
const UsageSignal = "command_usage"

type usageSignalInput struct {
	Command laxString            `json:"command"`
	Hints   map[string]laxString `json:"hints"`
}

type usageSignalReply struct {
	Code   int    `json:"code"`
	Output string `json:"output"`
}

// CountUnreadable serves UsageSignal.
func (sv *Service) CountUnreadable(sig json.RawMessage, pid int, aPID bool) ([]byte, error) {
	var in usageSignalInput
	_ = decodeRawJSON(sig, &in)
	hints := map[string]string{}
	for _, k := range sv.Grammar.Hints {
		if v := in.Hints[k].String(); v != "" {
			hints[k] = v
		}
	}
	var session int64
	if id, err := sv.Identifier(pid, aPID, hints, ""); err == nil && id != nil {
		session = id.SessionID
	}
	sv.Usage.Record(session, commandName(sv.Grammar, in.Command.String()), cmdusage.Error, "usage", 0)
	return encodeHandleJSON(usageSignalReply{Code: grammar.OK, Output: "ok"})
}
