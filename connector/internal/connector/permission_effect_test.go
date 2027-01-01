package connector

import (
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type permissionTool struct{ plainCompatTool }

func (*permissionTool) PermissionEffect(permission string) apiv3.PermissionEffect {
	return contract.UnpromptedOnly(permission)
}

func TestPermissionWithoutEffectIsSaidAndDeclared(t *testing.T) {
	tool := &permissionTool{plainCompatTool{name: "strict-less"}}
	for set, said := range map[string]bool{"": false, contract.BypassPermissions: false, "plan": true} {
		c := &Connector{
			Conf:    &config.MachineConfig{Tools: map[string]*config.ToolConfig{tool.name: {Permission: set}}},
			Tools:   []contract.Tool{tool},
			Journal: func(string) {},
		}
		notices := strings.Join(c.PermissionNotices(), "\n")
		if got := strings.Contains(notices, `tools.strict-less.permission "plan" has no effect`); got != said {
			t.Errorf("%q: notices %q, said want %v", set, notices, said)
		}
		entry := c.buildDeclarationInstallation(tool.name, false, map[string]string{}, map[string]string{}, nil)
		if (entry.PermissionEffect == apiv3.PermissionIgnored) != said {
			t.Errorf("%q: declared effect %q", set, entry.PermissionEffect)
		}
	}
}
