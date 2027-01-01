package providers

// At a zero balance the Requesty gateway refuses excess concurrency: the wait comes back as retry_at, not as a failure.
// Only the zero-cost whitelist models are offered, because the account is a free tier.

import (
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

const requestyProvider = "requesty"

// Mirrors the shipped whitelist of the OpenCode tool's guard (at spawn and in the catalog): keep the two lists identical.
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

type Requesty = openCodeGateway[requestyGateway]

func newRequesty(conf *config.AccountConfig) *Requesty {
	return newOpenCodeGateway[requestyGateway](conf)
}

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

func RequestyKeyFile(config string) string { return openCodeConfigKeyFile(config, requestyProvider) }

func OpenCodeConfigHasRequesty(config string) bool {
	return openCodeConfigNames(config, requestyProvider)
}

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

func RequestyAuthHas(raw []byte) bool { return openCodeAuthHas(raw, requestyProvider) }

func ParseRequestyAuth(raw []byte) string { return openCodeAuthKey(raw, requestyProvider) }

var (
	_ contract.Provider    = (*Requesty)(nil)
	_ contract.ReadsQuotas = (*Requesty)(nil)
)
