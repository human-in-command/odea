package pi

import "odea/connector/internal/contract"

var _ contract.NotApplicable = (*Agent)(nil)

// Pi runs autonomously and headless, so these capabilities do not apply.
func (*Agent) NotApplicable() map[string]string {
	return map[string]string{
		"odea/session.permission.answer": "pi runs its enabled built-in tools (read, bash, edit, write, …) without per-call approval; the run is launched --no-approve and the repository is approved in Odea",
		"odea/host.sessions.list":        "only conversations spawned by the connector are tracked",
	}
}
