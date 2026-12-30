package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/zcodevault"
	"odea/shared/apiv3"
)

// -- Z.ai -----------------------------------------------------------------

// Zai: the GLM Coding Plan. `zcodeCredentials`: the default of
// `zcode_credentials` (ZCode's contract.CredentialsPath, resolved by `All`).
type Zai struct {
	conf             *config.AccountConfig
	zcodeCredentials string
}

func (*Zai) Name() string  { return "zai" }
func (*Zai) Label() string { return "Z.ai" }

func (*Zai) WhyNot() map[string]string { return nil }

func (*Zai) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{"odea/account.quota.read": {
		Via:         "api.z.ai/api/monitor/usage/quota/limit, using the plan key in ZCode vault",
		Reliability: contract.Observed}}
}

// MachineAccounts: the plan if ZCode's vault exists, or if the configuration
// names it.
func (z *Zai) MachineAccounts() ([]contract.LocalAccount, error) {
	label, vault, quotaURL := "GLM Coding Plan", z.zcodeCredentials, ZaiQuota
	var tools []string
	configured := z.conf != nil && !z.conf.Disabled
	if configured {
		if z.conf.Label != "" {
			label = z.conf.Label
		}
		if len(z.conf.Tools) > 0 {
			tools = append([]string(nil), z.conf.Tools...)
		}
		if z.conf.ZCodeCredentials != "" {
			vault = z.conf.ZCodeCredentials
		}
		if z.conf.QuotaURL != "" {
			quotaURL = z.conf.QuotaURL
		}
	}
	if _, err := os.Stat(machine.Expand(vault)); !configured && (vault == "" || err != nil) {
		return nil, nil
	}
	return []contract.LocalAccount{{
		Provider: "zai", Label: contract.Truncate(label, 100), Type: "subscription",
		AccessMode: apiv3.AccessModeLogin, ConfiguredTools: tools,
		Conf: contract.AccountConf{ZcodeCredentialsPath: vault, QuotaURL: quotaURL},
	}}, nil
}

// Identifier: `zai:<account id>`, read from the NAME of the key of the
// plan's API key (the values, encrypted, are neither kept nor returned). In
// OAuth the plan key no longer exists: the identifier then comes from the
// providerId carried by the identity key `account-provider:<pid>:identity` —
// also stable, also drawn from a NAME of the vault, never from a value.
func (z *Zai) Identifier(c contract.LocalAccount) string {
	var vault map[string]json.RawMessage
	if !readJSONInto(valueOr(c.Conf.ZcodeCredentialsPath, z.zcodeCredentials), &vault) {
		return ""
	}
	names := make([]string, 0, len(vault))
	for k := range vault {
		names = append(names, k)
	}
	vault = nil
	if i := ZaiAccountID(names); i != "" {
		return "zai:" + i
	}
	if i := ZaiOAuthAccountID(names); i != "" {
		return "zai:" + i
	}
	return ""
}

// ZaiLimit holds one parsed quota window from Z.ai's quota API.
type ZaiLimit struct {
	Percent float64 `json:"percent"`
	ResetAt string  `json:"reset_at,omitempty"`
}

// ZaiQuotaSnapshot holds the parsed Z.ai quota response read by ZaiWindows and ZaiNoWindowReason.
type ZaiQuotaSnapshot struct {
	Source string               `json:"source,omitempty"`
	Limits map[string]*ZaiLimit `json:"limits,omitempty"`
	Level  string               `json:"level,omitempty"`
	Errors []string             `json:"errors,omitempty"`
}

type zaiAPILimit struct {
	Unit          jsonInt64 `json:"unit"`
	Number        jsonInt64 `json:"number"`
	Usage         jsonFloat `json:"usage"`
	CurrentValue  jsonFloat `json:"currentValue"`
	NextResetTime jsonInt64 `json:"nextResetTime"`
}

type zaiAPIData struct {
	Level  jsonString        `json:"level"`
	Limits []json.RawMessage `json:"limits"`
}

type zaiAPIResponse struct {
	Code    jsonFloat       `json:"code"`
	Success json.RawMessage `json:"success"`
	Msg     jsonString      `json:"msg"`
	Data    json.RawMessage `json:"data"`
}

func jsonTruthy(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte("false")) ||
		bytes.Equal(b, []byte(`""`)) || bytes.Equal(b, []byte("[]")) || bytes.Equal(b, []byte("{}")) {
		return false
	}
	if f, err := strconv.ParseFloat(string(b), 64); err == nil {
		return f != 0
	}
	return true
}

// zaiUnits: (`unit`, `number`) of a limit → the window (same numbering as
// the usage component of the ZCode application).
var zaiUnits = map[[2]int64]string{{3, 5}: "five_hour", {6, 1}: "week"}

// ZaiSnapshot: the response of the quota API → the snapshot ZaiWindows
// reads (`source`, `limits.<window>.{percent, reset_at}`, `level`,
// `errors`). A response without a readable limit: no limit, the error is
// said.
func ZaiSnapshot(status int, raw []byte) *ZaiQuotaSnapshot {
	snap := &ZaiQuotaSnapshot{Limits: map[string]*ZaiLimit{}}
	var body zaiAPIResponse
	if len(raw) == 0 || json.Unmarshal(raw, &body) != nil {
		snap.Errors = []string{fmt.Sprintf("quota API: HTTP %d without readable body", status)}
		return snap
	}
	var data zaiAPIData
	hasData := len(bytes.TrimSpace(body.Data)) > 0 && !bytes.Equal(bytes.TrimSpace(body.Data), []byte("null")) &&
		json.Unmarshal(body.Data, &data) == nil
	limits := map[string]*ZaiLimit{}
	if hasData && ((body.Code.ok && body.Code.val == 200) || jsonTruthy(body.Success)) {
		for _, item := range data.Limits {
			var l zaiAPILimit
			if json.Unmarshal(item, &l) != nil {
				continue
			}
			key, ok := zaiUnits[[2]int64{l.Unit.val, l.Number.val}]
			if !l.Unit.ok || !l.Number.ok || !ok || !l.Usage.ok || !l.CurrentValue.ok || l.Usage.val <= 0 {
				continue
			}
			limits[key] = &ZaiLimit{
				Percent: float64(int64(1000*l.CurrentValue.val/l.Usage.val+0.5)) / 10,
				ResetAt: resetMs(l.NextResetTime),
			}
		}
	}
	if len(limits) > 0 {
		snap.Source = "api"
		snap.Limits = limits
		snap.Level = string(data.Level)
		return snap
	}
	what := fmt.Sprintf("HTTP %d without details", status)
	if m := string(body.Msg); strings.TrimSpace(m) != "" {
		what = fmt.Sprintf("HTTP %d (%s)", status, contract.Truncate(m, 120))
	}
	snap.Errors = []string{"API quota : " + what}
	return snap
}

// resetMs: `nextResetTime` (milliseconds) as an ISO UTC instant, as
// glm-agents returned it; missing or unreadable: "" (no known reset).
func resetMs(n jsonInt64) string {
	if !n.ok || n.val <= 0 {
		return ""
	}
	return time.UnixMilli(n.val).UTC().Format("2006-01-02T15:04:05.000000Z")
}

// ReadQuotas: Z.ai's quota API, with the plan key read from ZCode's vault
// and decrypted in memory — never logged, never returned. A vault without a
// plan key (ZCode account in OAuth) is said AS SUCH: it is not a read
// failure, the plan's quotas only go through a plan key.
func (z *Zai) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	key, err := zcodevault.AccountKey(machine.Expand(valueOr(c.Conf.ZcodeCredentialsPath, z.zcodeCredentials)))
	if err != nil {
		if errors.Is(err, zcodevault.ErrNoPlanKey) {
			return nil, &contract.Failure{Reason: "Z.ai: no Z.ai plan key in vault (ZCode OAuth account: sessions OK, quotas unavailable)", Code: apiv3.QuotaReadAuthFailed}
		}
		return nil, &contract.Failure{Reason: "Z.ai: unreadable plan key in ZCode vault", Code: apiv3.QuotaReadAuthFailed}
	}
	address := valueOr(c.Conf.QuotaURL, ZaiQuota)
	status, raw, err := api.Request("GET", address, nil, map[string]string{
		"Authorization": "Bearer " + key, "User-Agent": Agent}, HTTPTimeout, nil)
	key = ""
	if err != nil {
		return nil, &contract.Failure{Reason: "Z.ai: no measurement (quota API unreachable)", Code: apiv3.QuotaReadReadFailed}
	}
	snap := ZaiSnapshot(status, raw)
	fen, reliability := ZaiWindows(snap)
	if len(fen) == 0 {
		return nil, &contract.Failure{Reason: ZaiNoWindowReason(snap), Code: apiv3.QuotaReadReadFailed}
	}
	return &contract.Quotas{Windows: fen, Plan: snap.Level, Reliability: reliability}, nil
}
