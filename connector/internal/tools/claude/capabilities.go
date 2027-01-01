package claude

import (
	"odea/connector/internal/contract"
	"odea/shared/toolcompat"
)

func (*Claude) Name() string        { return Tool }
func (*Claude) ShortName() string   { return "claude" }
func (*Claude) Label() string       { return "Claude Code" }
func (*Claude) Providers() []string { return []string{"anthropic"} }

// Claude Code keeps one global credentials file: no parallel accounts on one installation, by design.
func (*Claude) SupportsParallelAccounts() bool { return false }

var _ contract.ParallelAccounts = (*Claude)(nil)

func (*Claude) TestedRange() toolcompat.VersionRange {
	return toolcompat.VersionRange{Min: MessagingVersion, Max: "2.9.999"}
}

// Beyond this size Claude Code shows only a 2 KB preview of the SessionStart hook output
// (no other known byte limit).
func (*Claude) WelcomeCap() (int, int) { return 10000, 0 }

// The acknowledgement waits for the real entry (inputs.go): a message waiting on the machine stays
// "delivered, not read". Each message carries the reply footer, since Claude Code's envelope pushes towards SendMessage.
func (*Claude) Listening() bool   { return true }
func (*Claude) AckOnInput() bool  { return true }
func (*Claude) ReplyFooter() bool { return true }

func (*Claude) WhyNot() map[string]string {
	return map[string]string{"odea/session.compact.trigger": "Claude Code only compacts externally in -p/SDK mode, no path for " +
		"an interactive session"}
}

func (*Claude) AllMeans() map[string]contract.Means {
	o := contract.Observed
	return map[string]contract.Means{
		"odea/session.wake.push":         {Via: viaMessaging, Reliability: messagingReliability},
		"odea/session.context.read":      {Via: "session transcript: usage of the last assistant message (input + cache)", Reliability: o},
		"odea/session.model.read":        {Via: "session transcript: model of the last assistant message", Reliability: o},
		"odea/session.busy.read":         {Via: "registry ~/.claude/sessions/<pid>.json: status busy (in turn), idle/waiting/shell (idle; shell: a background job)", Reliability: o},
		"odea/session.activity.read":     {Via: "registry ~/.claude/sessions/<pid>.json: status busy → working, waiting → waiting (waitingFor; permission prompt: pending call read from transcript), idle → idle, shell → idle \"background job\"; since statusUpdatedAt", Reliability: o},
		"odea/session.tokens.read":       {Via: "session transcript: sum of message.usage, one count per message, excluding subagents", Reliability: o},
		"odea/session.permission.answer": {Via: "PermissionRequest hook: odea cale claude permission (human answer in Odea; without it, terminal dialog stays)", Reliability: o},
		"odea/host.session.spawn":        {Via: "claude --bg [--remote-control <name>]: background session (Remote Control only if configured: tools.claude-code.remote_control)", Reliability: o},
		"odea/session.terminate":         {Via: viaTerminate, Reliability: o},
		"odea/host.sessions.list":        {Via: "registry ~/.claude/sessions/<pid>.json (alive processes)", Reliability: o},
	}
}

const viaTerminate = "claude stop <job>; not spawned: process from ~/.claude/sessions registry " +
	"(key or pid, start verified), SIGTERM then SIGKILL"

func (c *Claude) Detail(id string, ctx any) string {
	s, _ := ctx.(*contract.LocalSession)
	if id != "odea/session.wake.push" || s == nil {
		return ""
	}
	if liv := c.deliveries.De(s); liv != nil {
		return liv.Detail()
	}
	return ""
}
