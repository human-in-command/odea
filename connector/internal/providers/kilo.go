package providers

// Kilo Gateway, served through OpenCode under the "kilo" provider: only the
// free variants of its models are ever offered to Odea, and the account is a
// free-tier subscription, never ZDR.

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

// Kilo detects and optionally reads quotas for Kilo Gateway free accounts.
type Kilo = openCodeGateway[kiloGateway]

func newKilo(conf *config.AccountConfig) *Kilo { return newOpenCodeGateway[kiloGateway](conf) }

// KiloKeyFile (pure): the key file of `provider.kilo`.
func KiloKeyFile(config string) string { return openCodeConfigKeyFile(config, kiloProvider) }

// OpenCodeConfigHasKilo (pure): OpenCode's config mentions Kilo Gateway.
func OpenCodeConfigHasKilo(config string) bool { return openCodeConfigNames(config, kiloProvider) }

// KiloCLIHasFreeModels (pure) reports whether `opencode models kilo` output
// lists at least one free Kilo model: a `:free` variant, or the free
// auto-router (`kilo/kilo-auto/free`).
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

// KiloAuthHas (pure): auth.json holds a `kilo` entry.
func KiloAuthHas(raw []byte) bool { return openCodeAuthHas(raw, kiloProvider) }

// ParseKiloAuth (pure): the token of the `kilo` entry.
func ParseKiloAuth(raw []byte) string { return openCodeAuthKey(raw, kiloProvider) }

var (
	_ contract.Provider    = (*Kilo)(nil)
	_ contract.ReadsQuotas = (*Kilo)(nil)
)
