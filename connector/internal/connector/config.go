// The owner's choices (Odea's Machines view) on the machine's tools, roots
// and accounts, and their application to the configuration read (GET
// /api/v3/connector/config).
package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/update"
	"odea/shared/apiv3"
)

// Choices: the owner's choices, `{tools, roots, tool_accounts, repositories,
// trusted_roots}` → key → state. `repositories`, the checkboxes of
// repositories, by normalized key (machine.RepositoryKey); `trusted_roots`
// (B), the "trust new repositories" option of each root.
type Choices map[string]map[string]string

// choiceKinds: the kinds of choices, matching the served configuration keys.
var choiceKinds = []string{"tools", "roots", "tool_accounts", "repositories", "trusted_roots"}

// ChosenState follows `etat_choisi` (pure): `confirmed`, `excluded`,
// otherwise `detected`.
func ChosenState(choices Choices, kind, key string) string {
	v := choices[kind][key]
	if v == "confirmed" || v == "excluded" {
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
	}
	for _, s := range sets {
		out[s.kind] = map[string]string{}
		for k, v := range s.m {
			if v != apiv3.ChoiceStateConfirmed && v != apiv3.ChoiceStateExcluded {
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
	o := pyjson.Obj(cfg)
	out := Choices{}
	for _, g := range choiceKinds {
		out[g] = map[string]string{}
		gr := pyjson.Obj(o.Get(g))
		for _, k := range gr.Keys() {
			if v, ok := gr.Get(k).(string); ok && (v == "confirmed" || v == "excluded") {
				if g == "repositories" {
					if k = machine.RepositoryKey(k); k == "" {
						continue
					}
				}
				out[g][k] = v
			}
		}
	}
	return out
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

// IgnoredSettings follows `reglages_ignores` (pure).
func IgnoredSettings(conf *pyjson.Object) []string {
	var out []string
	for _, g := range []string{"outils", "comptes"} {
		gr := pyjson.Obj(conf.Get(g))
		for _, k := range gr.Keys() {
			if b, ok := gr.Get(k).(bool); ok && !b {
				out = append(out, g+"."+k+" = false no longer excludes: exclude in Odea's Machines view")
			}
		}
	}
	return out
}

// ClaudeStoredLoginQuota reports whether reading Claude Code quota and
// model list through the stored login is enabled (true by default; false only
// when `claude_stored_login_quota` is explicitly false in config.json). Pure.
func ClaudeStoredLoginQuota(conf *pyjson.Object) bool {
	if conf == nil {
		return true
	}
	if b, ok := conf.Get("claude_stored_login_quota").(bool); ok && !b {
		return false
	}
	return true
}

// MetricsConf follows `conf_mesures`: nil if `"mesures": false`.
func MetricsConf(conf *pyjson.Object) *float64 {
	var raw any = pyjson.New()
	if conf.Has("mesures") {
		raw = conf.Get("mesures")
	}
	if b, ok := raw.(bool); ok && !b {
		return nil
	}
	tick := MetricsTickS
	if v := pyjson.Obj(raw).Get("toutes_les_s"); pyjson.Truthy(v) {
		if f, ok := pyFloat(v); ok {
			tick = f
		}
	}
	t := math.Max(MinMetricsTickS, tick)
	return &t
}

func pyFloat(v any) (float64, bool) {
	if s, ok := v.(string); ok {
		var f float64
		_, err := fmt.Sscan(strings.TrimSpace(s), &f)
		return f, err == nil
	}
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return pyjson.Number(v)
}

// Hide follows `masquer`: an abbreviated account identifier.
func Hide(ident string) any {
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
	return strings.Join(parts, ":")
}

// ReadConf follows `lire_conf`: missing → empty object; unreadable → error.
func ReadConf(path string) (*pyjson.Object, error) {
	p := machine.Expand(path)
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return pyjson.New(), nil
	}
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Load(b)
	if err != nil {
		return nil, err
	}
	o := pyjson.Obj(v)
	if o == nil {
		return nil, errors.New("JSON object expected")
	}
	return config.Internal(o), nil
}

func decodeConnectorConfig(raw []byte, cfg any) (choices Choices, name string, version any, pubKey string) {
	if len(raw) > 0 {
		var resp apiv3.ConnectorConfigResponse
		if json.Unmarshal(raw, &resp) == nil {
			if resp.Version != "" {
				version = resp.Version
			} else if o := pyjson.Obj(cfg); o != nil {
				version = o.Get("version")
			}
			return choicesFromConfigResponse(resp), resp.Machine, version, resp.PublicationKey
		}
	}
	choices = ReadChoices(cfg)
	o := pyjson.Obj(cfg)
	if v := o.Get("machine"); pyjson.Truthy(v) {
		name = pyjson.Str(v)
	}
	version = o.Get("version")
	if o != nil {
		pubKey, _ = o.Get("publication_key").(string)
	}
	return choices, name, version, pubKey
}

func (c *Connector) applyConfigValues(choices Choices, name string, version any) bool {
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
	c.configToReread = false
	return change
}

// ApplyConfig follows `appliquer_configuration`; true if
// something changed (it must be discovered and declared again).
func (c *Connector) ApplyConfig(cfg any) bool {
	choices, name, version, _ := decodeConnectorConfig(nil, cfg)
	switch v := cfg.(type) {
	case *apiv3.ConnectorConfigResponse:
		if v != nil {
			choices = choicesFromConfigResponse(*v)
			name = v.Machine
			if v.Version != "" {
				version = v.Version
			} else {
				version = nil
			}
		}
	case apiv3.ConnectorConfigResponse:
		choices = choicesFromConfigResponse(v)
		name = v.Machine
		if v.Version != "" {
			version = v.Version
		} else {
			version = nil
		}
	}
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
			pyjson.Str(c.configVersion), checkedList(c.choices["tools"]), checkedList(c.choices["roots"]), checkedList(c.choices["tool_accounts"]),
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
