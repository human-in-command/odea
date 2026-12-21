package config

// config.json is written with English keys. Legacy French keys are accepted
// on decode (with English winning when both are present). Unknown keys are
// preserved in Extra, and an unmodified decoded config re-encodes to its
// exact original bytes so rollbacks to older binaries never lose settings.

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// DecodeConfig parses config.json bytes into a typed MachineConfig, translating
// legacy French keys (with English winning) and preserving unknown fields.
func DecodeConfig(data []byte) (*MachineConfig, error) {
	raw, err := parseRawObject(data)
	if err != nil {
		return nil, err
	}
	cfg, err := decodeMachineConfig(raw)
	if err != nil {
		return nil, err
	}
	cfg.rawBytes = slices.Clone(data)
	if snap, err := canonicalSnapshot(cfg); err == nil {
		cfg.canonical = snap
	}
	return cfg, nil
}

// EncodeConfig serializes cfg into config.json bytes. When cfg was produced by
// DecodeConfig and nothing changed, the original bytes and formatting are
// returned unchanged. Otherwise canonical English keys are emitted and all
// preserved unknown fields are included.
func EncodeConfig(cfg *MachineConfig) ([]byte, error) {
	if cfg == nil {
		return []byte("{}\n"), nil
	}
	if len(cfg.rawBytes) > 0 {
		snap, err := canonicalSnapshot(cfg)
		if err == nil && bytes.Equal(snap, cfg.canonical) {
			return slices.Clone(cfg.rawBytes), nil
		}
	}
	node, err := marshalMachineConfig(cfg)
	if err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(node, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func canonicalSnapshot(cfg *MachineConfig) ([]byte, error) {
	node, err := marshalMachineConfig(cfg)
	if err != nil {
		return nil, err
	}
	return json.Marshal(node)
}

func parseRawObject(data []byte) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("JSON object expected")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil || raw == nil {
		return nil, errors.New("JSON object expected")
	}
	return raw, nil
}

func isNullJSON(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func pickKey(raw map[string]json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		if v, ok := raw[k]; ok {
			return v, true
		}
	}
	return nil, false
}

func copyExtra(raw map[string]json.RawMessage, known map[string]bool) map[string]json.RawMessage {
	var extra map[string]json.RawMessage
	for k, v := range raw {
		if known[k] {
			continue
		}
		if extra == nil {
			extra = map[string]json.RawMessage{}
		}
		extra[k] = slices.Clone(v)
	}
	return extra
}

func decodeMachineConfig(raw map[string]json.RawMessage) (*MachineConfig, error) {
	known := map[string]bool{
		"url": true, "machine": true, "token_file": true,
		"publication_key": true, "cle_publication": true,
		"publication_keys": true, "cles_publication": true,
		"quotas_every_s": true, "quotas_toutes_les_s": true,
		"claude_stored_login_quota": true, "allowed_global_mcps": true,
		"delivery": true, "livraison": true,
		"discovery": true, "decouverte": true,
		"metrics": true, "mesures": true,
		"tools": true, "outils": true,
		"accounts": true, "comptes": true,
	}
	cfg := &MachineConfig{Extra: copyExtra(raw, known)}
	if v, ok := raw["url"]; ok {
		cfg.URL, _ = decodeFlexString(v)
	}
	if v, ok := raw["machine"]; ok {
		cfg.Machine, _ = decodeFlexString(v)
	}
	if v, ok := raw["token_file"]; ok {
		cfg.TokenFile, _ = decodeFlexString(v)
	}
	if v, ok := pickKey(raw, "publication_key", "cle_publication"); ok {
		cfg.PublicationKey, _ = decodeStringOnly(v)
	}
	if v, ok := pickKey(raw, "publication_keys", "cles_publication"); ok {
		cfg.PublicationKeys, _ = decodeStringSlice(v)
	}
	if v, ok := pickKey(raw, "quotas_every_s", "quotas_toutes_les_s"); ok {
		if f, okF := decodeFlexFloat(v); okF {
			cfg.QuotasEveryS = &f
		}
	}
	if v, ok := raw["claude_stored_login_quota"]; ok {
		if b, okB := decodeFlexBool(v); okB {
			cfg.ClaudeStoredLoginQuota = &b
		}
	}
	if v, ok := raw["allowed_global_mcps"]; ok {
		if list, okL := decodeStringSlice(v); okL {
			cfg.AllowedGlobalMCPs = &list
		}
	}
	if v, ok := pickKey(raw, "delivery", "livraison"); ok {
		if b, okB := decodeFlexBool(v); okB {
			cfg.Delivery = &b
		}
	}
	if v, ok := pickKey(raw, "discovery", "decouverte"); ok {
		cfg.Discovery = decodeDiscovery(v)
	}
	if v, ok := pickKey(raw, "metrics", "mesures"); ok {
		cfg.Metrics = decodeMetrics(v)
	}
	if v, ok := pickKey(raw, "tools", "outils"); ok {
		cfg.Tools = decodeToolMap(v)
	}
	if v, ok := pickKey(raw, "accounts", "comptes"); ok {
		cfg.Accounts = decodeAccountMap(v)
	}
	return cfg, nil
}

func decodeDiscovery(raw json.RawMessage) *DiscoveryConfig {
	if isNullJSON(raw) {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if !b {
			return &DiscoveryConfig{Disabled: true}
		}
		return &DiscoveryConfig{boolTrue: true}
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return &DiscoveryConfig{}
	}
	known := map[string]bool{
		"roots": true, "racines": true,
		"depth": true, "profondeur": true,
		"every_s": true, "toutes_les_s": true,
		"exclusions": true, "hidden": true, "caches": true, "sessions": true,
	}
	d := &DiscoveryConfig{Extra: copyExtra(obj, known)}
	if v, ok := pickKey(obj, "roots", "racines"); ok {
		d.Roots, _ = decodeScalarSlice(v)
	}
	if v, ok := pickKey(obj, "depth", "profondeur"); ok {
		if n, okN := decodeFlexInt(v); okN {
			d.Depth = &n
		}
	}
	if v, ok := pickKey(obj, "every_s", "toutes_les_s"); ok {
		if f, okF := decodeFlexFloat(v); okF {
			d.EveryS = &f
		}
	}
	if v, ok := obj["exclusions"]; ok {
		if list, okL := decodeScalarSlice(v); okL {
			d.Exclusions = &list
		}
	}
	if v, ok := pickKey(obj, "hidden", "caches"); ok {
		if h, okH := decodeFlexBool(v); okH {
			d.Hidden = &h
		}
	}
	if v, ok := obj["sessions"]; ok {
		if s, okS := decodeFlexBool(v); okS {
			d.Sessions = &s
		}
	}
	return d
}

func decodeMetrics(raw json.RawMessage) *MetricsConfig {
	if isNullJSON(raw) {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if !b {
			return &MetricsConfig{Disabled: true}
		}
		return &MetricsConfig{boolTrue: true}
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return &MetricsConfig{}
	}
	known := map[string]bool{"every_s": true, "toutes_les_s": true}
	m := &MetricsConfig{Extra: copyExtra(obj, known)}
	if v, ok := pickKey(obj, "every_s", "toutes_les_s"); ok {
		if f, okF := decodeFlexFloat(v); okF {
			m.EveryS = &f
		}
	}
	return m
}

func decodeToolMap(raw json.RawMessage) map[string]*ToolConfig {
	if isNullJSON(raw) {
		return nil
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return nil
	}
	out := make(map[string]*ToolConfig, len(obj))
	for name, val := range obj {
		out[name] = decodeTool(val)
	}
	return out
}

func decodeTool(raw json.RawMessage) *ToolConfig {
	if isNullJSON(raw) {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if !b {
			return &ToolConfig{Disabled: true}
		}
		return &ToolConfig{boolTrue: true}
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return nil
	}
	known := map[string]bool{
		"binary": true, "binaire": true,
		"repositories": true, "depots": true,
		"models": true, "modeles": true,
		"dead_after_min": true, "morte_apres_min": true,
		"permission": true, "env": true, "args": true,
		"allowed_global_mcps": true, "home": true, "base": true,
		"claude_dir": true, "config": true, "max_price": true, "remote_control": true,
	}
	tc := &ToolConfig{Extra: copyExtra(obj, known)}
	decodeToolStrings(tc, obj)
	if v, ok := pickKey(obj, "repositories", "depots"); ok {
		tc.Repositories = decodeStringMap(v)
	}
	if v, ok := pickKey(obj, "models", "modeles"); ok {
		tc.Models = decodeModels(v)
	}
	if v, ok := pickKey(obj, "dead_after_min", "morte_apres_min"); ok {
		if f, okF := decodeFlexFloat(v); okF {
			tc.DeadAfterMin = &f
		}
	}
	if v, ok := obj["env"]; ok {
		tc.Env = decodeStringMap(v)
	}
	decodeToolArgs(tc, obj)
	if v, ok := obj["allowed_global_mcps"]; ok {
		if list, okL := decodeStringSlice(v); okL {
			tc.AllowedGlobalMCPs = &list
		}
	}
	if v, ok := obj["remote_control"]; ok {
		if b, okB := decodeFlexBool(v); okB {
			tc.RemoteControl = &b
		}
	}
	return tc
}

func decodeToolStrings(tc *ToolConfig, obj map[string]json.RawMessage) {
	pairs := []struct {
		dst  *string
		keys []string
	}{
		{&tc.Binary, []string{"binary", "binaire"}},
		{&tc.Permission, []string{"permission"}},
		{&tc.Home, []string{"home"}},
		{&tc.Base, []string{"base"}},
		{&tc.ClaudeDir, []string{"claude_dir"}},
		{&tc.Config, []string{"config"}},
		{&tc.MaxPrice, []string{"max_price"}},
	}
	for _, p := range pairs {
		if v, ok := pickKey(obj, p.keys...); ok {
			*p.dst, _ = decodeFlexString(v)
		}
	}
}

// decodeToolArgs keeps the raw value in Extra when an entry is not a string, so
// that a launch can refuse it and a rewrite preserves it.
func decodeToolArgs(tc *ToolConfig, obj map[string]json.RawMessage) {
	v, ok := obj["args"]
	if !ok {
		return
	}
	tc.Args, _ = decodeStringSlice(v)
	var items []json.RawMessage
	if json.Unmarshal(v, &items) != nil || len(items) == len(tc.Args) {
		return
	}
	tc.argsRejected = true
	if tc.Extra == nil {
		tc.Extra = map[string]json.RawMessage{}
	}
	tc.Extra["args"] = slices.Clone(v)
}

func decodeModels(raw json.RawMessage) []ModelConfig {
	if isNullJSON(raw) {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := make([]ModelConfig, 0, len(items))
	for _, item := range items {
		if m, ok := decodeModel(item); ok {
			out = append(out, m)
		}
	}
	return out
}

func decodeModel(raw json.RawMessage) (ModelConfig, bool) {
	if isNullJSON(raw) {
		return ModelConfig{}, false
	}
	var bare string
	if json.Unmarshal(raw, &bare) == nil {
		return ModelConfig{ID: bare, Bare: true}, true
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		if s, ok := decodeFlexString(raw); ok {
			return ModelConfig{ID: s, Bare: true}, true
		}
		return ModelConfig{}, false
	}
	known := map[string]bool{
		"id": true, "label": true, "libelle": true,
		"default": true, "defaut": true, "window": true, "fenetre": true,
	}
	m := ModelConfig{Extra: copyExtra(obj, known)}
	if v, ok := obj["id"]; ok {
		m.ID, _ = decodeFlexString(v)
	}
	if v, ok := pickKey(obj, "label", "libelle"); ok {
		m.Label, _ = decodeFlexString(v)
	}
	if v, ok := pickKey(obj, "default", "defaut"); ok {
		m.Default, _ = decodeFlexBool(v)
	}
	if v, ok := pickKey(obj, "window", "fenetre"); ok {
		if n, okN := decodeFlexInt(v); okN {
			m.Window = n
		}
	}
	return m, true
}

func decodeStringOnly(raw json.RawMessage) (string, bool) {
	if isNullJSON(raw) {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	return "", false
}

func decodeFlexString(raw json.RawMessage) (string, bool) {
	if isNullJSON(raw) {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s, true
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if b {
			return "true", true
		}
		return "false", true
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil && n.String() != "" {
		return n.String(), true
	}
	return "", false
}

func decodeFlexFloat(raw json.RawMessage) (float64, bool) {
	if isNullJSON(raw) {
		return 0, false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if b {
			return 1, true
		}
		return 0, true
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return f, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func decodeFlexInt(raw json.RawMessage) (int, bool) {
	if isNullJSON(raw) {
		return 0, false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if b {
			return 1, true
		}
		return 0, true
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return int(f), true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		cleaned := strings.TrimSpace(strings.ReplaceAll(s, "_", ""))
		if parsed, err := strconv.Atoi(cleaned); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func decodeFlexBool(raw json.RawMessage) (bool, bool) {
	if isNullJSON(raw) {
		return false, false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, true
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return f != 0, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s) != "" && strings.ToLower(strings.TrimSpace(s)) != "false", true
	}
	return false, false
}

func decodeStringSlice(raw json.RawMessage) ([]string, bool) {
	if isNullJSON(raw) {
		return nil, false
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := decodeStringOnly(item); ok {
			out = append(out, s)
		}
	}
	return out, true
}

func decodeScalarSlice(raw json.RawMessage) ([]string, bool) {
	if isNullJSON(raw) {
		return nil, false
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := decodeFlexString(item); ok {
			out = append(out, s)
		}
	}
	return out, true
}

func decodeStringMap(raw json.RawMessage) map[string]string {
	if isNullJSON(raw) {
		return nil
	}
	obj, err := parseRawObject(raw)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		if s, ok := decodeFlexString(v); ok {
			out[k] = s
		}
	}
	return out
}
