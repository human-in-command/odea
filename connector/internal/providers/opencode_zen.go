package providers

// OpenCode Zen Free: the free models of OpenCode's own `opencode` provider.

import (
	"errors"
	"io"
	"net/http"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

const openCodeZenProvider = "opencode"

type zenGateway struct{}

func (zenGateway) spec() gatewaySpec {
	return gatewaySpec{
		provider: openCodeZenProvider, label: "OpenCode Zen", planName: "OpenCode Zen Free",
		keyPrefix: "opencode:zen:", freeKey: "opencode:zen:free",
		keyFile: OpenCodeZenKeyFile, configNames: OpenCodeConfigHasZen,
		authNames: OpenCodeAuthHasZen, parseAuth: ParseOpenCodeZenAuth,
		cliListsFree: func(output, _ string, _ *config.AccountConfig) bool { return OpenCodeCLIHasFreeModels(output) },
	}
}

// OpenCodeZen detects and optionally reads quotas for OpenCode Zen Free accounts.
type OpenCodeZen = openCodeGateway[zenGateway]

func newOpenCodeZen(conf *config.AccountConfig) *OpenCodeZen {
	return newOpenCodeGateway[zenGateway](conf)
}

func fetchOpenCodeZenQuota(endpoint, token string) (int, []byte, http.Header, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, nil, nil, errors.New("OpenCode Zen request failed")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", Agent)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: HTTPTimeout, CheckRedirect: api.CheckRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, errors.New("OpenCode Zen unreachable")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return resp.StatusCode, body, resp.Header, nil
}

var (
	_ contract.Provider    = (*OpenCodeZen)(nil)
	_ contract.ReadsQuotas = (*OpenCodeZen)(nil)
)
