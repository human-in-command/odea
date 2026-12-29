package config

import (
	"encoding/json"
	"slices"
)

func setJSONField(obj map[string]json.RawMessage, key string, val any) error {
	b, err := json.Marshal(val)
	if err != nil {
		return err
	}
	obj[key] = b
	return nil
}

func startJSONObject(extra map[string]json.RawMessage) map[string]json.RawMessage {
	obj := make(map[string]json.RawMessage, len(extra)+8)
	for k, v := range extra {
		obj[k] = slices.Clone(v)
	}
	return obj
}

func nonNilSlice(s *[]string) []string {
	if s == nil || *s == nil {
		return []string{}
	}
	return *s
}

func marshalMachineConfig(cfg *MachineConfig) (map[string]json.RawMessage, error) {
	obj := startJSONObject(cfg.Extra)
	if err := marshalMachineScalars(obj, cfg); err != nil {
		return nil, err
	}
	if cfg.Discovery != nil {
		raw, err := marshalDiscovery(cfg.Discovery)
		if err != nil {
			return nil, err
		}
		obj["discovery"] = raw
	}
	if cfg.Metrics != nil {
		raw, err := marshalMetrics(cfg.Metrics)
		if err != nil {
			return nil, err
		}
		obj["metrics"] = raw
	}
	if cfg.Tools != nil {
		toolsObj := make(map[string]json.RawMessage, len(cfg.Tools))
		for name, tc := range cfg.Tools {
			raw, err := marshalTool(tc)
			if err != nil {
				return nil, err
			}
			toolsObj[name] = raw
		}
		if err := setJSONField(obj, "tools", toolsObj); err != nil {
			return nil, err
		}
	}
	if cfg.Accounts != nil {
		accObj := make(map[string]json.RawMessage, len(cfg.Accounts))
		for name, ac := range cfg.Accounts {
			raw, err := marshalAccount(ac)
			if err != nil {
				return nil, err
			}
			accObj[name] = raw
		}
		if err := setJSONField(obj, "accounts", accObj); err != nil {
			return nil, err
		}
	}
	return obj, nil
}

func marshalMachineScalars(obj map[string]json.RawMessage, cfg *MachineConfig) error {
	for _, s := range []struct {
		key string
		val string
	}{
		{"url", cfg.URL},
		{"machine", cfg.Machine},
		{"token_file", cfg.TokenFile},
		{"publication_key", cfg.PublicationKey},
	} {
		if s.val != "" {
			if err := setJSONField(obj, s.key, s.val); err != nil {
				return err
			}
		}
	}
	if len(cfg.PublicationKeys) > 0 {
		if err := setJSONField(obj, "publication_keys", cfg.PublicationKeys); err != nil {
			return err
		}
	}
	if cfg.QuotasEveryS != nil {
		if err := setJSONField(obj, "quotas_every_s", *cfg.QuotasEveryS); err != nil {
			return err
		}
	}
	if cfg.ClaudeStoredLoginQuota != nil {
		if err := setJSONField(obj, "claude_stored_login_quota", *cfg.ClaudeStoredLoginQuota); err != nil {
			return err
		}
	}
	if cfg.AllowedGlobalMCPs != nil {
		if err := setJSONField(obj, "allowed_global_mcps", nonNilSlice(cfg.AllowedGlobalMCPs)); err != nil {
			return err
		}
	}
	if cfg.Delivery != nil {
		if err := setJSONField(obj, "delivery", *cfg.Delivery); err != nil {
			return err
		}
	}
	return nil
}

// The period and the hidden folder setting keep the names `toutes_les_s` and
// `caches`: an older binary reads no other, so a rollback keeps them.
func marshalDiscovery(d *DiscoveryConfig) (json.RawMessage, error) {
	if d.Disabled {
		return json.Marshal(false)
	}
	if d.boolTrue && len(d.Extra) == 0 && len(d.Roots) == 0 && d.Depth == nil &&
		d.EveryS == nil && d.Exclusions == nil && d.Hidden == nil && d.Sessions == nil {
		return json.Marshal(true)
	}
	obj := startJSONObject(d.Extra)
	if len(d.Roots) > 0 {
		if err := setJSONField(obj, "roots", d.Roots); err != nil {
			return nil, err
		}
	}
	if d.Depth != nil {
		if err := setJSONField(obj, "depth", *d.Depth); err != nil {
			return nil, err
		}
	}
	if d.EveryS != nil {
		if err := setJSONField(obj, "toutes_les_s", *d.EveryS); err != nil {
			return nil, err
		}
	}
	if d.Exclusions != nil {
		if err := setJSONField(obj, "exclusions", nonNilSlice(d.Exclusions)); err != nil {
			return nil, err
		}
	}
	if d.Hidden != nil {
		if err := setJSONField(obj, "caches", *d.Hidden); err != nil {
			return nil, err
		}
	}
	if d.Sessions != nil {
		if err := setJSONField(obj, "sessions", *d.Sessions); err != nil {
			return nil, err
		}
	}
	return json.Marshal(obj)
}

func marshalMetrics(m *MetricsConfig) (json.RawMessage, error) {
	if m.Disabled {
		return json.Marshal(false)
	}
	if m.boolTrue && len(m.Extra) == 0 && m.EveryS == nil {
		return json.Marshal(true)
	}
	obj := startJSONObject(m.Extra)
	if m.EveryS != nil {
		if err := setJSONField(obj, "every_s", *m.EveryS); err != nil {
			return nil, err
		}
	}
	return json.Marshal(obj)
}

func toolHasObjectFields(t *ToolConfig) bool {
	return len(t.Extra) > 0 || t.Binary != "" || len(t.Repositories) > 0 ||
		len(t.Models) > 0 || t.DeadAfterMin != nil || t.Permission != "" ||
		len(t.Env) > 0 || len(t.Args) > 0 || t.AllowedGlobalMCPs != nil ||
		t.Home != "" || t.Base != "" || t.ClaudeDir != "" || t.Config != "" || t.MaxPrice != "" ||
		t.RemoteControl != nil
}

func marshalTool(t *ToolConfig) (json.RawMessage, error) {
	if t == nil {
		return json.RawMessage("null"), nil
	}
	if t.Disabled && !toolHasObjectFields(t) {
		return json.Marshal(false)
	}
	if t.boolTrue && !toolHasObjectFields(t) {
		return json.Marshal(true)
	}
	obj := startJSONObject(t.Extra)
	if err := marshalToolFields(obj, t); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

// optionalField is a key written only when its setting is present.
type optionalField struct {
	key     string
	present bool
	val     any
}

func setPresentFields(obj map[string]json.RawMessage, fields []optionalField) error {
	for _, f := range fields {
		if !f.present {
			continue
		}
		if err := setJSONField(obj, f.key, f.val); err != nil {
			return err
		}
	}
	return nil
}

func stringField(key, val string) optionalField {
	return optionalField{key: key, present: val != "", val: val}
}

func marshalToolFields(obj map[string]json.RawMessage, t *ToolConfig) error {
	var models []json.RawMessage
	for _, m := range t.Models {
		raw, err := marshalModel(m)
		if err != nil {
			return err
		}
		models = append(models, raw)
	}
	return setPresentFields(obj, []optionalField{
		stringField("binary", t.Binary),
		stringField("permission", t.Permission),
		stringField("home", t.Home),
		stringField("base", t.Base),
		stringField("claude_dir", t.ClaudeDir),
		stringField("config", t.Config),
		stringField("max_price", t.MaxPrice),
		{"repositories", len(t.Repositories) > 0, t.Repositories},
		{"models", len(models) > 0, models},
		{"dead_after_min", t.DeadAfterMin != nil, t.DeadAfterMin},
		{"env", len(t.Env) > 0, t.Env},
		{"args", len(t.Args) > 0 && !t.argsRejected, t.Args},
		{"remote_control", t.RemoteControl != nil, t.RemoteControl},
		{"allowed_global_mcps", t.AllowedGlobalMCPs != nil, nonNilSlice(t.AllowedGlobalMCPs)},
	})
}

func marshalModel(m ModelConfig) (json.RawMessage, error) {
	if m.Bare && m.Label == "" && !m.Default && m.Window == 0 && len(m.Extra) == 0 {
		return json.Marshal(m.ID)
	}
	obj := startJSONObject(m.Extra)
	if m.ID != "" {
		if err := setJSONField(obj, "id", m.ID); err != nil {
			return nil, err
		}
	}
	if m.Label != "" {
		if err := setJSONField(obj, "label", m.Label); err != nil {
			return nil, err
		}
	}
	if m.Default {
		if err := setJSONField(obj, "default", true); err != nil {
			return nil, err
		}
	}
	if m.Window != 0 {
		if err := setJSONField(obj, "window", m.Window); err != nil {
			return nil, err
		}
	}
	return json.Marshal(obj)
}

func accountHasObjectFields(a *AccountConfig) bool {
	return len(a.Extra) > 0 || a.Label != "" || len(a.Tools) > 0 ||
		a.Credentials != "" || a.AuthFile != "" || a.ZCodeCredentials != "" ||
		a.Config != "" || a.URL != "" || a.QuotaURL != "" || a.Enabled != nil ||
		a.KeyFile != "" || len(a.KeyFiles) > 0 || a.TokenFile != "" || a.EnvVar != "" || a.EnvFile != "" ||
		len(a.Whitelist) > 0 || a.Binary != "" || a.BaseURL != "" || a.StatusURL != "" ||
		a.ProviderID != "" || a.AccountKey != "" || a.ColdStartMarginS != nil || len(a.Endpoints) > 0
}

func marshalAccount(a *AccountConfig) (json.RawMessage, error) {
	if a == nil {
		return json.RawMessage("null"), nil
	}
	if a.Disabled && !accountHasObjectFields(a) {
		return json.Marshal(false)
	}
	if a.boolTrue && !accountHasObjectFields(a) {
		return json.Marshal(true)
	}
	if a.stringForm && a.KeyFile != "" && len(a.Extra) == 0 && a.Label == "" && len(a.Tools) == 0 && !a.Disabled {
		return json.Marshal(a.KeyFile)
	}
	if a.sliceForm {
		items := make([]json.RawMessage, 0, len(a.Endpoints))
		for _, ep := range a.Endpoints {
			raw, err := marshalAccount(ep)
			if err != nil {
				return nil, err
			}
			items = append(items, raw)
		}
		return json.Marshal(items)
	}
	obj := startJSONObject(a.Extra)
	if err := marshalAccountFields(obj, a); err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

func marshalAccountFields(obj map[string]json.RawMessage, a *AccountConfig) error {
	var keyFiles []json.RawMessage
	for _, entry := range a.KeyFiles {
		raw, err := marshalAccount(entry)
		if err != nil {
			return err
		}
		keyFiles = append(keyFiles, raw)
	}
	var endpoints []json.RawMessage
	for _, ep := range a.Endpoints {
		raw, err := marshalAccount(ep)
		if err != nil {
			return err
		}
		endpoints = append(endpoints, raw)
	}
	return setPresentFields(obj, []optionalField{
		stringField("label", a.Label),
		stringField("credentials", a.Credentials),
		stringField("auth_file", a.AuthFile),
		stringField("zcode_credentials", a.ZCodeCredentials),
		stringField("config", a.Config),
		stringField("url", a.URL),
		stringField("quota_url", a.QuotaURL),
		stringField(a.keyFileName(), a.KeyFile),
		stringField("token_file", a.TokenFile),
		stringField("env_var", a.EnvVar),
		stringField("env_file", a.EnvFile),
		stringField("binary", a.Binary),
		stringField("base_url", a.BaseURL),
		stringField("status_url", a.StatusURL),
		stringField("provider_id", a.ProviderID),
		stringField("account_key", a.AccountKey),
		{"tools", len(a.Tools) > 0, a.Tools},
		{"enabled", a.Enabled != nil, a.Enabled},
		{"whitelist", len(a.Whitelist) > 0, a.Whitelist},
		{"cold_start_margin_s", a.ColdStartMarginS != nil, a.ColdStartMarginS},
		{"key_files", len(keyFiles) > 0, keyFiles},
		{"endpoints", len(endpoints) > 0, endpoints},
	})
}
