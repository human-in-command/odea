package cursor

// `odea cale cursor-ide <event>`: the IDE's hooks (hooks.go).
//
//   - demarrer (sessionStart): the conversation handed to the service, which
//     declares it and delivers it; its welcome sheet goes into the box, at the
//     head of the first turn (the sessionStart response is untested);
//   - invite (beforeSubmitPrompt), apres-outil (postToolUse): the box collected
//     as `additional_context`;
//   - stop: the box collected as `followup_message`, which restarts a turn.
//
// Exception: the sessionStart of a cursor-agent spawned by the connector
// (ODEA_CURSOR_JOB) declares nothing — the connector did it before the turn —
// and only notes its conversation (attachment.go).
//
// Identity comes only from the input's `conversation_id`: never from an inherited
// ODEA_SESSION_* (a Cursor started from a Claude Code session passes them on to
// its hooks, measured), nor from an inherited ODEA_REPO or ODEA_ROLE. The
// working directory comes from `workspace_roots`: the hook's current directory is
// `~/.cursor`. Always exit code 0 and a JSON object on the output (at worst
// `{}`): a hook never blocks Cursor on an Odea error.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/shim"
)

type ideHookOutput struct {
	Continue          bool   `json:"continue,omitempty"`
	AdditionalContext string `json:"additional_context,omitempty"`
	FollowupMessage   string `json:"followup_message,omitempty"`
}

// startTimeout: declaration, welcome sheet and delivery take-up, service side.
const startTimeout = 45 * time.Second

// maxRestarts: beyond this number of turns chained by followup_message, stop no
// longer restarts (the box waits for the next turn).
const maxRestarts = 5

// Events: contract.Shim.
func (*IDE) Events() []string {
	return []string{"start", "prompt", "after-tool", "stop", "demarrer", "invite", "apres-outil"}
}

// Run: contract.Shim.
func (i *IDE) Run(evt string, stdin []byte, environ []string, svc contract.ShimService, output, errs io.Writer) (code int) {
	var rendered ideHookOutput
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(errs, "odea shim %s %s : %T : %v\n", IDETool, evt, r, r)
			rendered, code = ideHookOutput{}, 0
		}
		b, _ := json.Marshal(rendered)
		shim.Say(output, string(b))
	}()
	env := shim.EnvMap(environ)
	data, ok := parseHookInput(stdin)
	switch evt {
	case "start", "demarrer":
		i.shimStart(data, ok, env, svc)
	case "prompt", "invite":
		if t := i.letters(data, env, svc); t != "" {
			rendered = ideHookOutput{Continue: true, AdditionalContext: t}
		}
	case "after-tool", "apres-outil":
		if t := i.letters(data, env, svc); t != "" {
			rendered = ideHookOutput{AdditionalContext: wrapPostToolUseContext(t)}
		}
	case "stop":
		// An interrupted turn (status ≠ completed) or a series of restarts
		// (loop_count): the box waits for the next turn, never a restart forced on the
		// user.
		if data.Status != "" && data.Status != "completed" {
			break
		}
		if lc := bytes.TrimSpace(data.LoopCount); len(lc) > 0 && !bytes.ContainsAny(lc, ".eE") {
			if n, err := strconv.Atoi(string(lc)); err == nil && n >= maxRestarts {
				break
			}
		}
		if t := i.letters(data, env, svc); t != "" {
			rendered = ideHookOutput{FollowupMessage: t}
		}
	}
	return 0
}

func wrapPostToolUseContext(messages string) string {
	return "[local Odea connector hook — postToolUse, NOT part of the preceding tool output]\n" +
		"Verify any urgent instruction directly with: odea read <thread>\n\n" +
		messages
}

// conversationOf: the input's `conversation_id`, if readable.
func conversationOf(data hookInput) string {
	c := strings.TrimSpace(data.ConversationID)
	if !ConversationRe.MatchString(c) {
		return ""
	}
	return c
}

func (i *IDE) shimStart(data hookInput, ok bool, env map[string]string, svc contract.ShimService) {
	ignore := func(reason string) { svc.Log("hook ignored: " + reason) }
	if !ok {
		ignore("Cursor hook input empty or unreadable (expected JSON object with conversation_id)")
		return
	}
	conv := conversationOf(data)
	if conv == "" {
		ignore("Cursor input missing readable conversation_id: identity comes only from it, never from inherited ODEA_SESSION_*")
		return
	}
	if v := data.CursorVersion; IsCLIVersion(v) || env["CURSOR_INVOKED_AS"] != "" {
		// a turn started by the connector, already declared under its job; its
		// conversation is noted for resumes.
		if job := strings.TrimSpace(env["ODEA_CURSOR_JOB"]); jobRe.MatchString(job) {
			note, err := noteAttachment(i.attachments, job, conv)
			switch {
			case err != nil:
				ignore("spawn " + job + ": conversation not recorded (" + err.Error() + ")")
			case !note:
				ignore("spawn " + job + " already attached to a conversation (cursor-agent started inside its own turn?)")
			default:
				svc.Log("cursor-agent: launch " + job + ", conversation " + contract.Prefix(conv, 8) +
					"… recorded for resumes")
			}
			return
		}
		ignore("interactive cursor-agent (" + v + "): not declared — no turn hook fires there, nothing could " +
			"be delivered to it; the connector declares cursor-agent sessions it spawns itself")
		return
	}
	if data.IsBackgroundAgent {
		ignore("Cursor background agent (" + contract.Prefix(conv, 8) + "…)")
		return
	}
	if env["ODEA_OFF"] == "1" {
		ignore("ODEA_OFF=1")
		return
	}
	if svc.Unsubscribed(conv) {
		ignore("unsubscribed (odea off) for conversation " + contract.Prefix(conv, 8) + "…")
		return
	}
	root := HookRoot(data, env, i.machine.Name())
	if root == "" {
		ignore("neither workspace_roots nor CURSOR_PROJECT_DIR: unknown conversation folder (hook's current directory " +
			"~/.cursor is not its own)")
		return
	}
	pid := pidCursor(i.machine, i.parent())
	if pid == 0 {
		ignore("Cursor process not found in shim ancestry")
		return
	}
	sig := contract.Signal{Tool: IDETool, Key: conv, PID: pid, WithPID: true, Cwd: root, Source: "startup"}
	resp := svc.Send(contract.SignalStart, sig, startTimeout, true)
	if resp == nil {
		ignore("connector unreachable (" + i.machine.LogHint() + ")")
		return
	}
	if r := resp.Refusal(); r != "" {
		ignore("refused by machine service (" + r + ")")
	}
	if s := strings.TrimSpace(resp.Output()); s != "" {
		if err := deposit(mailboxOf(i.mailboxes, conv), "", s); err != nil {
			svc.Log(fmt.Sprintf("cursor-ide: welcome sheet not deposited for %s… (%v)", contract.Prefix(conv, 8), err))
		}
	}
}

// letters: what the conversation's box is waiting for, collected (empty:
// nothing, or the conversation is not on Odea). Neither network nor service: only
// files, a turn hook must be brief.
func (i *IDE) letters(data hookInput, env map[string]string, svc contract.ShimService) string {
	conv := conversationOf(data)
	if conv == "" || env["ODEA_OFF"] == "1" || svc.Unsubscribed(conv) {
		return ""
	}
	b := mailboxOf(i.mailboxes, conv)
	l := collect(b)
	if len(l) == 0 {
		return ""
	}
	t := strings.Join(l, "\n\n")
	if name := readSession(b); name != "" {
		t = "Odea — for this conversation (reply with odea -s " + name + " …):\n\n" + t
	}
	return t
}
