package providers

// Requesty, served through OpenCode under the "requesty" provider: only the
// models of the zero-cost whitelist are ever offered, and the account is a
// free-tier subscription, never ZDR. At a zero balance the gateway refuses
// excess concurrency: a wait the server turns into retry_at, not a failure.

import (
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

const requestyProvider = "requesty"

// requestyDefaultWhitelist is the zero-cost whitelist this connector
// version recognizes, mirroring `provider.requesty.whitelist` in the
// machine's OpenCode configuration. The machine's own list, when readable,
// replaces it for CLI detection; the OpenCode tool's guard holds the same
// shipped list at spawn and in the catalog.
var requestyDefaultWhitelist = []string{
	"google/gemma-4-31b-it",
	"nvidia/nemotron-3-ultra-550b-a55b",
	"nvidia/nemotron-3.5-lightning-30b-a3b",
	"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning",
}

type requestyGateway struct{}

func (requestyGateway) spec() gatewaySpec {
	return gatewaySpec{
		provider: requestyProvider, label: "Requesty", planName: "Requesty",
		keyPrefix: "requesty:key:", freeKey: "requesty:free",
		keyFile: RequestyKeyFile, configNames: OpenCodeConfigHasRequesty,
		authNames: RequestyAuthHas, parseAuth: ParseRequestyAuth,
		cliListsFree: func(output, home string, conf *config.AccountConfig) bool {
			return RequestyCLIHasWhitelistedModels(output, requestyMachineWhitelist(home, conf))
		},
	}
}

// Requesty detects and optionally reads quotas for Requesty free accounts.
type Requesty = openCodeGateway[requestyGateway]

func newRequesty(conf *config.AccountConfig) *Requesty {
	return newOpenCodeGateway[requestyGateway](conf)
}

// requestyMachineWhitelist returns the machine's declared zero-cost whitelist
// (OpenCode's config, else the connector's section), or the shipped default.
func requestyMachineWhitelist(home string, conf *config.AccountConfig) []string {
	if home != "" {
		for _, name := range []string{"opencode.json", "opencode.jsonc"} {
			b, err := os.ReadFile(filepath.Join(home, ".config", "opencode", name))
			if err != nil {
				continue
			}
			if wl := RequestyWhitelist(string(b)); len(wl) > 0 {
				return wl
			}
		}
	}
	if conf != nil && !conf.Disabled {
		if wl := NormalizeRequestyWhitelist(conf.Whitelist); len(wl) > 0 {
			return wl
		}
	}
	return requestyDefaultWhitelist
}

// RequestyKeyFile (pure): the key file of `provider.requesty`.
func RequestyKeyFile(config string) string { return openCodeConfigKeyFile(config, requestyProvider) }

// OpenCodeConfigHasRequesty (pure): OpenCode's config mentions Requesty.
func OpenCodeConfigHasRequesty(config string) bool {
	return openCodeConfigNames(config, requestyProvider)
}

// NormalizeRequestyWhitelist (pure): trimmed, lowercased, without a
// leading `requesty/`; blanks and entries with whitespace or braces
// dropped, duplicates removed in first-seen order.
func NormalizeRequestyWhitelist(entries []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range entries {
		s := strings.ToLower(strings.TrimSpace(e))
		s = strings.TrimPrefix(s, requestyProvider+"/")
		if s == "" || strings.ContainsAny(s, " \t\r\n{}") || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// RequestyWhitelist (pure) reads `provider.requesty.whitelist` from
// OpenCode's config, normalized; empty when none is declared.
func RequestyWhitelist(config string) []string {
	doc := parseOpenCodeConfig(config)
	if doc == nil {
		return nil
	}
	p, ok := doc.Provider["requesty"]
	if !ok {
		return nil
	}
	return NormalizeRequestyWhitelist(p.Whitelist)
}

// RequestyCLIHasWhitelistedModels (pure) reports whether
// `opencode models requesty` output lists at least one whitelisted model.
// An empty whitelist falls back to the shipped default list.
func RequestyCLIHasWhitelistedModels(output string, whitelist []string) bool {
	wl := NormalizeRequestyWhitelist(whitelist)
	if len(wl) == 0 {
		wl = requestyDefaultWhitelist
	}
	allowed := make(map[string]bool, len(wl))
	for _, id := range wl {
		allowed[id] = true
	}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(line, requestyProvider+"/") || strings.ContainsAny(line, " \t{") {
			continue
		}
		if allowed[strings.TrimPrefix(line, requestyProvider+"/")] {
			return true
		}
	}
	return false
}

// RequestyAuthHas (pure): auth.json holds a `requesty` entry.
func RequestyAuthHas(raw []byte) bool { return openCodeAuthHas(raw, requestyProvider) }

// ParseRequestyAuth (pure): the token of the `requesty` entry.
func ParseRequestyAuth(raw []byte) string { return openCodeAuthKey(raw, requestyProvider) }

var (
	_ contract.Provider    = (*Requesty)(nil)
	_ contract.ReadsQuotas = (*Requesty)(nil)
)
