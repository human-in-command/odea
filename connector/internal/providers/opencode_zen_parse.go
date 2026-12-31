package providers

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

// OpenCodeZenQuotas (pure) parses optional quota JSON from an OpenCode Zen
// quota endpoint. Supports either explicit `windows[]`, a `daily` counter
// (`{used, limit, resets_at}`), or top-level `{used, limit, resets_at}`.
func OpenCodeZenQuotas(body []byte, now time.Time) (*contract.Quotas, error) {
	var doc struct {
		Plan    string `json:"plan"`
		Windows []struct {
			Scope       string  `json:"scope"`
			Window      string  `json:"window"`
			Utilization float64 `json:"utilization"`
			ResetsAt    string  `json:"resets_at"`
		} `json:"windows"`
		Daily *struct {
			Used     float64 `json:"used"`
			Limit    float64 `json:"limit"`
			ResetsAt string  `json:"resets_at"`
		} `json:"daily"`
		Used     float64 `json:"used"`
		Limit    float64 `json:"limit"`
		ResetsAt string  `json:"resets_at"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, errors.New("OpenCode Zen quota: unreadable JSON")
	}
	var wins []contract.Window
	for _, w := range doc.Windows {
		name := strings.TrimSpace(w.Window)
		if name == "" || w.Utilization < 0 {
			continue
		}
		wins = append(wins, contract.Window{
			Scope:       strings.TrimSpace(w.Scope),
			Window:      name,
			Utilization: min(max(w.Utilization, 0), 100),
			ResetAt:     strings.TrimSpace(w.ResetsAt),
		})
	}
	if len(wins) == 0 && doc.Daily != nil && doc.Daily.Limit > 0 {
		u := min(max(doc.Daily.Used/doc.Daily.Limit*100, 0), 100)
		res := strings.TrimSpace(doc.Daily.ResetsAt)
		if res == "" {
			y, m, d := now.UTC().Date()
			res = time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
		}
		wins = append(wins, contract.Window{Window: "day", Utilization: u, ResetAt: res,
			Used: &doc.Daily.Used, Limit: &doc.Daily.Limit})
	}
	if len(wins) == 0 && doc.Limit > 0 {
		u := min(max(doc.Used/doc.Limit*100, 0), 100)
		res := strings.TrimSpace(doc.ResetsAt)
		if res == "" {
			y, m, d := now.UTC().Date()
			res = time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
		}
		wins = append(wins, contract.Window{Window: "day", Utilization: u, ResetAt: res,
			Used: &doc.Used, Limit: &doc.Limit})
	}
	if len(wins) == 0 {
		return nil, errors.New("OpenCode Zen quota: no readable quota window")
	}
	return &contract.Quotas{
		Windows:     wins,
		Plan:        strings.TrimSpace(doc.Plan),
		Reliability: contract.Observed,
	}, nil
}

// OpenCodeZenKeyFile (pure): the key file of `provider.opencode`.
func OpenCodeZenKeyFile(config string) string {
	return openCodeConfigKeyFile(config, openCodeZenProvider)
}

// OpenCodeConfigHasZen (pure): OpenCode's config mentions OpenCode Zen.
func OpenCodeConfigHasZen(config string) bool {
	return openCodeConfigNames(config, openCodeZenProvider)
}

// OpenCodeCLIHasFreeModels (pure) reports whether `opencode models opencode`
// output lists at least one free OpenCode Zen model (either a `-free` / `:free`
// variant or the permanent free `big-pickle` model).
func OpenCodeCLIHasFreeModels(output string) bool {
	for _, raw := range strings.Split(output, "\n") {
		line := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(line, "opencode/") || strings.ContainsAny(line, " \t{") {
			continue
		}
		id := strings.TrimPrefix(line, "opencode/")
		if id == "" {
			continue
		}
		if id == "big-pickle" || strings.HasSuffix(id, "-free") || strings.HasSuffix(id, ":free") {
			return true
		}
	}
	return false
}

// OpenCodeAuthHasZen (pure): auth.json holds an `opencode` entry.
func OpenCodeAuthHasZen(raw []byte) bool { return openCodeAuthHas(raw, openCodeZenProvider) }

// ParseOpenCodeZenAuth (pure): the token of the `opencode` entry.
func ParseOpenCodeZenAuth(raw []byte) string { return openCodeAuthKey(raw, openCodeZenProvider) }
