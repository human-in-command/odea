package contract

import (
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type AccessCapabilities interface {
	AcceptedAccess() []apiv3.AcceptedAccess
}

func ToolManaged(provider string, modes ...apiv3.AccessMode) []apiv3.AcceptedAccess {
	out := make([]apiv3.AcceptedAccess, 0, len(modes))
	for _, mode := range modes {
		out = append(out, apiv3.AcceptedAccess{Provider: provider, AccessMode: mode, Delivery: apiv3.KeyDeliveryToolManaged})
	}
	return out
}

func KeyInEnvironment(providers []string) []apiv3.AcceptedAccess {
	sorted := slices.Sorted(slices.Values(providers))
	out := make([]apiv3.AcceptedAccess, 0, len(sorted))
	for _, provider := range sorted {
		out = append(out, apiv3.AcceptedAccess{
			Provider: provider, AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryPerProcessEnv,
		})
	}
	return out
}

func (c LocalAccount) ServingTools(registry []Tool) []string {
	if len(c.ConfiguredTools) > 0 {
		return slices.Clone(c.ConfiguredTools)
	}
	delivery := apiv3.KeyDeliveryToolManaged
	if strings.EqualFold(strings.TrimSpace(c.Type), string(apiv3.ToolAccountTypeAPI)) {
		delivery = apiv3.KeyDeliveryPerProcessEnv
	}
	names := []string{}
	for _, tool := range registry {
		declared, ok := tool.(AccessCapabilities)
		if ok && slices.Contains(declared.AcceptedAccess(), apiv3.AcceptedAccess{
			Provider: c.Provider, AccessMode: c.AccessMode, Delivery: delivery,
		}) {
			names = append(names, tool.Name())
		}
	}
	return names
}
