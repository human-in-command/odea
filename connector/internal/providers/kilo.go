package providers

// Only the free variants of its models are ever offered to Odea: the account is a free-tier subscription.

import (
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

const kiloProvider = "kilo"

type kiloGateway struct{}

func (kiloGateway) spec() gatewaySpec {
	return gatewaySpec{
		provider: kiloProvider, label: "Kilo Gateway", planName: "Kilo Gateway",
		keyPrefix: "kilo:key:", freeKey: "kilo:free",
		keyFile: KiloKeyFile, configNames: OpenCodeConfigHasKilo,
		authNames: KiloAuthHas, parseAuth: ParseKiloAuth,
		cliListsFree: func(output, _ string, _ *config.AccountConfig) bool { return KiloCLIHasFreeModels(output) },
	}
}

type Kilo = openCodeGateway[kiloGateway]

func newKilo(conf *config.AccountConfig) *Kilo { return newOpenCodeGateway[kiloGateway](conf) }

func KiloKeyFile(config string) string { return openCodeConfigKeyFile(config, kiloProvider) }

func OpenCodeConfigHasKilo(config string) bool { return openCodeConfigNames(config, kiloProvider) }

func KiloCLIHasFreeModels(output string) bool {
	for _, raw := range strings.Split(output, "\n") {
		line := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(line, "kilo/") || strings.ContainsAny(line, " \t{") {
			continue
		}
		id := strings.TrimPrefix(line, "kilo/")
		if id == "" {
			continue
		}
		if id == "kilo-auto/free" || strings.HasSuffix(id, ":free") {
			return true
		}
	}
	return false
}

func KiloAuthHas(raw []byte) bool { return openCodeAuthHas(raw, kiloProvider) }

func ParseKiloAuth(raw []byte) string { return openCodeAuthKey(raw, kiloProvider) }

var (
	_ contract.Provider    = (*Kilo)(nil)
	_ contract.ReadsQuotas = (*Kilo)(nil)
)
