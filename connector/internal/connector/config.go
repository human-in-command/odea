// The owner's choices (Odea's Machines view) on the machine's tools, roots
// and accounts, and their application to the configuration read (GET
// /api/v3/connector/config).
package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/update"
	"odea/shared/apiv3"
)

// Choices: the owner's choices, `{tools, roots, tool_accounts, repositories,
// trusted_roots, global_mcps}` → key → state. `global_mcps`, the machine's
// allowlist of global MCP servers by name: any entry turns the server-side
// audit on (see ServerAllowedGlobalMCPs). `repositories`, the checkboxes of
// repositories, by normalized key (machine.RepositoryKey); `trusted_roots`
// (B), the "trust new repositories" option of each root.
type Choices map[string]map[string]string

// choiceKinds: the kinds of choices, matching the served configuration keys.
var choiceKinds = []string{"tools", "roots", "tool_accounts", "repositories", "trusted_roots", GlobalMCPsKind}

// GlobalMCPsKind is the Choices kind of the server-side global MCP allowlist.
const GlobalMCPsKind = "global_mcps"

// ChosenState returns the stored choice state, defaulting to "detected".
func ChosenState(choices Choices, kind, key string) string {
	v := choices[kind][key]
	if v == "confirmed" || v == "excluded" || (kind == "tools" && v == "removed") {
		return v
	}
	return "detected"
}

func choicesFromConfigResponse(resp apiv3.ConnectorConfigResponse) Choices {
	out := Choices{}
	sets := []struct {
		kind string
		m    map[string]apiv3.ChoiceState
	}{
		{"tools", resp.Tools},
		{"roots", resp.Roots},
		{"tool_accounts", resp.ToolAccounts},
		{"repositories", resp.Repositories},
		{"trusted_roots", resp.TrustedRoots},
		{GlobalMCPsKind, resp.GlobalMCPs},
	}
	for _, s := range sets {
		out[s.kind] = map[string]string{}
		for k, v := range s.m {
			if v != apiv3.ChoiceStateConfirmed && v != apiv3.ChoiceStateExcluded && (s.kind != "tools" || v != apiv3.ChoiceStateRemoved) {
				continue
			}
			if s.kind == "repositories" {
				if k = machine.RepositoryKey(k); k == "" {
					continue
				}
			}
			out[s.kind][k] = string(v)
		}
	}
	return out
}

type rawChoicesFields struct {
	Tools        json.RawMessage `json:"tools"`
	Roots        json.RawMessage `json:"roots"`
	ToolAccounts json.RawMessage `json:"tool_accounts"`
	Repositories json.RawMessage `json:"repositories"`
	TrustedRoots json.RawMessage `json:"trusted_roots"`
	GlobalMCPs   json.RawMessage `json:"global_mcps"`
}

func choicesFromRawFields(fields rawChoicesFields) Choices {
	out := Choices{}
	sets := []struct {
		kind string
		raw  json.RawMessage
	}{
		{"tools", fields.Tools},
		{"roots", fields.Roots},
		{"tool_accounts", fields.ToolAccounts},
		{"repositories", fields.Repositories},
		{"trusted_roots", fields.TrustedRoots},
		{GlobalMCPsKind, fields.GlobalMCPs},
	}
	for _, s := range sets {
		out[s.kind] = map[string]string{}
		if rawIsNull(s.raw) {
			continue
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(s.raw, &m) != nil {
			continue
		}
		for k, rawVal := range m {
			v, ok := rawString(rawVal)
			if !ok || (v != "confirmed" && v != "excluded" && (s.kind != "tools" || v != "removed")) {
				continue
			}
			if s.kind == "repositories" {
				if k = machine.RepositoryKey(k); k == "" {
					continue
				}
			}
			out[s.kind][k] = v
		}
	}
	return out
}

// ReadChoices follows `lire_choix` (pure).
func ReadChoices(cfg any) Choices {
	switch v := cfg.(type) {
	case *apiv3.ConnectorConfigResponse:
		if v != nil {
			return choicesFromConfigResponse(*v)
		}
		return choicesFromConfigResponse(apiv3.ConnectorConfigResponse{})
	case apiv3.ConnectorConfigResponse:
		return choicesFromConfigResponse(v)
	}
	payload := marshalRawFallback(nil, cfg)
	if len(payload) == 0 {
		return choicesFromConfigResponse(apiv3.ConnectorConfigResponse{})
	}
	var resp apiv3.ConnectorConfigResponse
	if json.Unmarshal(payload, &resp) == nil {
		return choicesFromConfigResponse(resp)
	}
	var fields rawChoicesFields
	if json.Unmarshal(payload, &fields) != nil {
		return choicesFromConfigResponse(apiv3.ConnectorConfigResponse{})
	}
	return choicesFromRawFields(fields)
}

// TrustedRoots (B): the confirmed roots that carry the "trust new
// repositories" option, sorted. Pure.
func TrustedRoots(choices Choices) []string {
	var out []string
	for r, e := range choices["roots"] {
		if e == "confirmed" && choices["trusted_roots"][r] == "confirmed" {
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

// RepositoryApproved: is the repository approved in Odea? Its checkbox is
// authoritative (ticked yes, unticked no); without a checkbox, it is
// approved under a trusted root (B). The judge of
// contract.RepositoryApproval, the counterpart of the server's
// `approbation_depot`.
func (c *Connector) RepositoryApproved(repo string) bool {
	k := machine.RepositoryKey(repo)
	if k == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.choices["repositories"][k] {
	case "confirmed":
		return true
	case "excluded":
		return false
	}
	_, ok := machine.UnderRepositoryRoot(k, TrustedRoots(c.choices))
	return ok
}

func equalChoices(a, b Choices) bool {
	for _, g := range choiceKinds {
		if len(a[g]) != len(b[g]) {
			return false
		}
		for k, v := range a[g] {
			if b[g][k] != v {
				return false
			}
		}
	}
	return true
}

// ServerAllowedGlobalMCPs is the allowlist the owner keeps in Odea for the
// machine's global MCP servers: nil when no decision exists (the server does
// not turn the audit on), otherwise the sorted names allowed, possibly none
// (every decision excludes).
func ServerAllowedGlobalMCPs(choices Choices) []string {
	decided := choices[GlobalMCPsKind]
	if len(decided) == 0 {
		return nil
	}
	allowed := []string{}
	for name, state := range decided {
		if state == "confirmed" {
			allowed = append(allowed, name)
		}
	}
	slices.Sort(allowed)
	return allowed
}

// MachineAllowedGlobalMCPs is the allowlist wired into the auditing tools: the
// union of the server decisions and the machine-level `allowed_global_mcps` of
// config.json (which keeps its meaning, ADR 0002). nil only when neither turns
// the audit on. The tools add their own per-tool list on top.
func MachineAllowedGlobalMCPs(conf *config.MachineConfig, choices Choices) []string {
	var file []string
	if conf != nil {
		file = mcpconf.ReadAllowedGlobals(conf.GlobalMCPs())
	}
	return mcpconf.MergeAllowedGlobals(ServerAllowedGlobalMCPs(choices), file)
}

// wireGlobalMCPs hands the machine allowlist to every tool that audits its
// global MCP files, without restart: the next launch or resume checks against
// it. Callers hold c.mu.
func (c *Connector) wireGlobalMCPs(choices Choices) {
	allowed := MachineAllowedGlobalMCPs(c.Conf, choices)
	for _, o := range c.Tools {
		if p, ok := o.(contract.GlobalMCPPolicy); ok {
			p.WireAllowedGlobalMCPs(allowed)
		}
	}
}

func checkedList(states map[string]string) int {
	n := 0
	for _, v := range states {
		if v == "confirmed" {
			n++
		}
	}
	return n
}

// EffectiveRules follows `regles_effectives` (pure): only the CONFIRMED
// roots are used; the others are kept for the inventory.
func EffectiveRules(rawOnes *contract.Rules, choices Choices) *contract.Rules {
	if rawOnes == nil {
		return nil
	}
	r := *rawOnes
	r.Candidates = append([]string(nil), rawOnes.Roots...)
	r.Roots, r.ToConfirm, r.Excluded = []string{}, []string{}, []string{}
	for _, c := range r.Candidates {
		switch ChosenState(choices, "roots", c) {
		case "confirmed":
			r.Roots = append(r.Roots, c)
		case "detected":
			r.ToConfirm = append(r.ToConfirm, c)
		case "excluded":
			r.Excluded = append(r.Excluded, c)
		}
	}
	return &r
}

// OutsideRootsExcluded follows `hors_racines_exclues` (pure).
func OutsideRootsExcluded(path string, r *contract.Rules) bool {
	if _, ok := machine.UnderRoot(path, r.Excluded); !ok {
		return true
	}
	_, ok := machine.UnderRoot(path, r.Roots)
	return ok
}

// confirmedRepositoryChoices returns sorted canonical paths of repositories or
// plain folders confirmed in choices, excluding `/`, the home directory,
// confirmed roots (or folders holding one), and paths under excluded roots.
func (c *Connector) confirmedRepositoryChoices(r *contract.Rules) []string {
	c.mu.Lock()
	raw := make([]string, 0, len(c.choices["repositories"]))
	for k, state := range c.choices["repositories"] {
		if state == "confirmed" {
			raw = append(raw, k)
		}
	}
	c.mu.Unlock()
	sort.Strings(raw)
	home := machine.RealPath(machine.PersonalFolder())
	var roots []string
	if r != nil {
		roots = make([]string, 0, len(r.Roots))
		for _, root := range r.Roots {
			roots = append(roots, machine.RealPath(root))
		}
	}
	out := make([]string, 0, len(raw))
	for _, k := range raw {
		if k == "" || k == "/" {
			continue
		}
		real := machine.RealPath(k)
		if samePathOS(real, home) || samePathOS(k, home) {
			continue
		}
		if len(roots) > 0 && (machine.RootConflict(runtime.GOOS, real, roots) || machine.RootConflict(runtime.GOOS, k, roots)) {
			continue
		}
		if r != nil && !OutsideRootsExcluded(k, r) {
			continue
		}
		out = append(out, k)
	}
	return out
}

func samePathOS(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(machine.WindowsPath(a), machine.WindowsPath(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// IgnoredSettings follows `reglages_ignores` (pure).
func IgnoredSettings(conf *config.MachineConfig) []string {
	if conf == nil {
		return nil
	}
	var out []string
	ignored := func(key string) {
		out = append(out, key+" = false no longer excludes: exclude in Odea's Machines view")
	}
	for _, name := range slices.Sorted(maps.Keys(conf.Tools)) {
		if t := conf.Tools[name]; t != nil && t.Disabled {
			ignored("tools." + name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(conf.Accounts)) {
		if a := conf.Accounts[name]; a != nil && a.Disabled {
			ignored("accounts." + name)
		}
	}
	return out
}

// ClaudeStoredLoginQuota reports whether reading Claude Code quota and
// model list through the stored login is enabled (true by default; false only
// when `claude_stored_login_quota` is explicitly false in config.json). Pure.
func ClaudeStoredLoginQuota(conf *config.MachineConfig) bool {
	return conf == nil || conf.ClaudeStoredLoginQuota == nil || *conf.ClaudeStoredLoginQuota
}

// MetricsConf follows `conf_mesures`: nil if `"metrics": false`.
func MetricsConf(conf *config.MachineConfig) *float64 {
	tick := MetricsTickS
	if conf != nil && conf.Metrics != nil {
		if conf.Metrics.Disabled {
			return nil
		}
		if v := conf.Metrics.EveryS; v != nil && *v != 0 {
			tick = *v
		}
	}
	t := math.Max(MinMetricsTickS, tick)
	return &t
}

// Hide follows `masquer`: an abbreviated account identifier.
func Hide(ident string) *string {
	if ident == "" {
		return nil
	}
	parts := strings.Split(ident, ":")
	for i, p := range parts {
		if i > 0 {
			r := []rune(p)
			if len(r) > 4 {
				r = r[:4]
			}
			parts[i] = string(r) + "…"
		}
	}
	out := strings.Join(parts, ":")
	return &out
}

// ReadConf follows `lire_conf`: missing → empty configuration; unreadable → error.
func ReadConf(path string) (*config.MachineConfig, error) {
	p := machine.Expand(path)
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &config.MachineConfig{}, nil
	}
	if err != nil {
		return nil, err
	}
	return config.DecodeConfig(b)
}

type rawConnectorConfigResponse struct {
	Machine        json.RawMessage `json:"machine"`
	Version        json.RawMessage `json:"version"`
	Tools          json.RawMessage `json:"tools"`
	Roots          json.RawMessage `json:"roots"`
	ToolAccounts   json.RawMessage `json:"tool_accounts"`
	Repositories   json.RawMessage `json:"repositories"`
	TrustedRoots   json.RawMessage `json:"trusted_roots"`
	GlobalMCPs     json.RawMessage `json:"global_mcps"`
	PublicationKey json.RawMessage `json:"publication_key"`
	Timezone       json.RawMessage `json:"timezone"`
}

func decodeConnectorConfig(raw []byte, cfg any) (choices Choices, name string, version configVersion, pubKey string) {
	payload := marshalRawFallback(raw, cfg)
	if len(payload) == 0 {
		return choicesFromConfigResponse(apiv3.ConnectorConfigResponse{}), "", configVersion{}, ""
	}
	var resp apiv3.ConnectorConfigResponse
	if json.Unmarshal(payload, &resp) == nil {
		if resp.Version != "" {
			version = configVersionFromString(resp.Version)
		} else {
			var ver struct {
				Version json.RawMessage `json:"version"`
			}
			if json.Unmarshal(payload, &ver) == nil {
				version = newConfigVersion(ver.Version)
			}
		}
		return choicesFromConfigResponse(resp), resp.Machine, version, resp.PublicationKey
	}
	var rawResp rawConnectorConfigResponse
	if json.Unmarshal(payload, &rawResp) != nil {
		return choicesFromConfigResponse(apiv3.ConnectorConfigResponse{}), "", configVersion{}, ""
	}
	choices = choicesFromRawFields(rawChoicesFields{
		Tools:        rawResp.Tools,
		Roots:        rawResp.Roots,
		ToolAccounts: rawResp.ToolAccounts,
		Repositories: rawResp.Repositories,
		TrustedRoots: rawResp.TrustedRoots,
		GlobalMCPs:   rawResp.GlobalMCPs,
	})
	name = rawStrOrEmpty(rawResp.Machine)
	version = newConfigVersion(rawResp.Version)
	pubKey, _ = rawString(rawResp.PublicationKey)
	return choices, name, version, pubKey
}

func (c *Connector) applyConfigValues(choices Choices, name string, version configVersion) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	change := !equalChoices(choices, c.choices) || name != c.machineName
	c.choices, c.machineName = choices, name
	c.configVersion = version
	states := map[string]string{}
	for _, x := range c.Tools {
		states[x.Name()] = ChosenState(choices, "tools", x.Name())
	}
	c.states = states
	c.rules = EffectiveRules(c.rawRules, choices)
	c.wireGlobalMCPs(choices)
	c.configToReread = false
	return change
}

// ApplyConfig follows `appliquer_configuration`; true if
// something changed (it must be discovered and declared again).
func (c *Connector) ApplyConfig(cfg any) bool {
	switch v := cfg.(type) {
	case *apiv3.ConnectorConfigResponse:
		if v == nil {
			c.setTimezone("")
			return c.applyConfigValues(choicesFromConfigResponse(apiv3.ConnectorConfigResponse{}), "", configVersion{})
		}
		var ver configVersion
		if v.Version != "" {
			ver = configVersionFromString(v.Version)
		}
		c.setTimezone(v.Timezone)
		return c.applyConfigValues(choicesFromConfigResponse(*v), v.Machine, ver)
	case apiv3.ConnectorConfigResponse:
		var ver configVersion
		if v.Version != "" {
			ver = configVersionFromString(v.Version)
		}
		c.setTimezone(v.Timezone)
		return c.applyConfigValues(choicesFromConfigResponse(v), v.Machine, ver)
	}
	choices, name, version, _ := decodeConnectorConfig(nil, cfg)
	c.setTimezone(decodeConnectorTimezone(nil, cfg))
	return c.applyConfigValues(choices, name, version)
}

// ReadConfig follows `lire_configuration`.
func (c *Connector) ReadConfig() (bool, error) {
	raw, cfg, err := c.callRaw("GET", "/api/v3/connector/config", nil)
	if err != nil {
		var r *api.Refusal
		if !errors.As(err, &r) || r.Code != 404 {
			return false, err
		}
		c.Journal("config: not served by Odea (legacy server) — everything remains pending confirmation")
		raw, cfg = nil, nil
	}
	choices, name, version, pubKey := decodeConnectorConfig(raw, cfg)
	c.setTimezone(decodeConnectorTimezone(raw, cfg))
	change := c.applyConfigValues(choices, name, version)
	if c.ConfigFile != "" && strings.TrimSpace(pubKey) != "" {
		if pinnedOne, err := update.PinPublicationKey(c.ConfigFile, pubKey); err != nil {
			c.Journal(fmt.Sprintf("signing key: %v", err))
		} else if pinnedOne {
			c.Journal("Ed25519 signing key pinned in config.json (TOFU)")
		}
	}
	if change {
		c.mu.Lock()
		var states []string
		for _, o := range c.Tools {
			states = append(states, o.Name()+" "+c.states[o.Name()])
		}
		l := "no tool"
		if len(states) > 0 {
			l = strings.Join(states, ", ")
		}
		c.Journal(fmt.Sprintf("owner choices applied (version %s): %d tool(s), %d root(s), %d account(s), %d project(s) enabled; %s",
			c.configVersion.String(), checkedList(c.choices["tools"]), checkedList(c.choices["roots"]), checkedList(c.choices["tool_accounts"]),
			checkedList(c.choices["repositories"]), l))
		c.mu.Unlock()
	}
	return change, nil
}

// RawRules: the discovery rules of the local configuration (nil:
// discovery turned off), before the owner's choices.
func (c *Connector) RawRules() *contract.Rules {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rawRules
}

// MachineName: the machine's name in Odea ("" as long as the configuration
// has not been read).
func (c *Connector) MachineName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.machineName
}
