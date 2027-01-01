package connector

import (
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type permissionTool struct{ launcherTool }

func (*permissionTool) PermissionEffect(permission string) apiv3.PermissionEffect {
	return contract.UnpromptedOnly(permission)
}

func TestPermissionWithoutEffectIsSaidAndDeclared(t *testing.T) {
	tool := &permissionTool{}
	for set, said := range map[string]bool{"": false, contract.BypassPermissions: false, "plan": true} {
		conn := &Connector{
			Conf:    &config.MachineConfig{Tools: map[string]*config.ToolConfig{tool.Name(): {Permission: set}}},
			Tools:   []contract.Tool{tool},
			Journal: func(string) {},
		}
		notices := strings.Join(conn.PermissionNotices(), "\n")
		if got := strings.Contains(notices, `tools.cursor-agent.permission "plan" has no effect`); got != said {
			t.Errorf("%q: notices %q, said want %v", set, notices, said)
		}
		entry := conn.buildDeclarationInstallation(tool.Name(), false, map[string]string{}, map[string]string{}, nil)
		if (entry.PermissionEffect == apiv3.PermissionIgnored) != said {
			t.Errorf("%q: declared effect %q", set, entry.PermissionEffect)
		}
	}
}
