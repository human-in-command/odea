package gemini

import "odea/connector/internal/contract"

var _ contract.NotApplicable = (*Agent)(nil)

func (*Agent) NotApplicable() map[string]string {
	return map[string]string{
		"odea/session.permission.answer": "runs in autonomous bypass mode without interactive permission prompts",
		"odea/host.sessions.list":        "only conversations spawned by the connector are tracked",
	}
}
