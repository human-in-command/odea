package config

import "encoding/json"

// MachineConfig is the typed representation of ~/.odea/config.json.
// Legacy French keys are accepted on decode (with English keys winning when
// both are present), unknown keys are preserved in Extra across encode, and
// an unmodified decoded config re-encodes to its exact original bytes.
type MachineConfig struct {
	URL                    string                     `json:"url,omitempty"`
	Machine                string                     `json:"machine,omitempty"`
	TokenFile              string                     `json:"token_file,omitempty"`
	PublicationKey         string                     `json:"publication_key,omitempty"`
	PublicationKeys        []string                   `json:"publication_keys,omitempty"`
	QuotasEveryS           *float64                   `json:"quotas_every_s,omitempty"`
	ClaudeStoredLoginQuota *bool                      `json:"claude_stored_login_quota,omitempty"`
	AllowedGlobalMCPs      *[]string                  `json:"allowed_global_mcps,omitempty"`
	Delivery               *bool                      `json:"delivery,omitempty"`
	Discovery              *DiscoveryConfig           `json:"discovery,omitempty"`
	Metrics                *MetricsConfig             `json:"metrics,omitempty"`
	Tools                  map[string]*ToolConfig     `json:"tools,omitempty"`
	Accounts               map[string]*AccountConfig  `json:"accounts,omitempty"`
	Extra                  map[string]json.RawMessage `json:"-"`

	rawBytes  []byte
	canonical []byte
}

// ToolSection returns the configuration for tool when present, or nil.
func (c *MachineConfig) ToolSection(name string) *ToolConfig {
	if c == nil || c.Tools == nil {
		return nil
	}
	return c.Tools[name]
}

// AccountSection returns the configuration for provider when present, or nil.
// A bare `true` names no setting and reads as absent.
func (c *MachineConfig) AccountSection(name string) *AccountConfig {
	if c == nil || c.Accounts == nil {
		return nil
	}
	a := c.Accounts[name]
	if a != nil && a.boolTrue && !accountHasObjectFields(a) {
		return nil
	}
	return a
}

// GlobalMCPs returns the configured allowed_global_mcps list pointer, or nil.
func (c *MachineConfig) GlobalMCPs() *[]string {
	if c == nil {
		return nil
	}
	return c.AllowedGlobalMCPs
}

// DiscoveryConfig models the discovery / decouverte section of config.json,
// supporting either boolean false (disabled) or a configuration object.
type DiscoveryConfig struct {
	Disabled   bool                       `json:"-"`
	Roots      []string                   `json:"roots,omitempty"`
	Depth      *int                       `json:"depth,omitempty"`
	EveryS     *float64                   `json:"every_s,omitempty"`
	Exclusions *[]string                  `json:"exclusions,omitempty"`
	Hidden     *bool                      `json:"hidden,omitempty"`
	Sessions   *bool                      `json:"sessions,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`

	boolTrue bool
}

// MetricsConfig models the metrics / mesures section of config.json,
// supporting either boolean false (disabled) or {every_s}.
type MetricsConfig struct {
	Disabled bool                       `json:"-"`
	EveryS   *float64                   `json:"every_s,omitempty"`
	Extra    map[string]json.RawMessage `json:"-"`

	boolTrue bool
}

// ToolConfig models an entry under tools.<name> / outils.<name>, supporting
// either a legacy boolean (false) or a tool configuration object.
type ToolConfig struct {
	Disabled          bool                       `json:"-"`
	Binary            string                     `json:"binary,omitempty"`
	Repositories      map[string]string          `json:"repositories,omitempty"`
	Models            []ModelConfig              `json:"models,omitempty"`
	DeadAfterMin      *float64                   `json:"dead_after_min,omitempty"`
	Permission        string                     `json:"permission,omitempty"`
	Env               map[string]string          `json:"env,omitempty"`
	Args              []string                   `json:"args,omitempty"`
	AllowedGlobalMCPs *[]string                  `json:"allowed_global_mcps,omitempty"`
	Home              string                     `json:"home,omitempty"`
	Base              string                     `json:"base,omitempty"`
	ClaudeDir         string                     `json:"claude_dir,omitempty"`
	Config            string                     `json:"config,omitempty"`
	MaxPrice          string                     `json:"max_price,omitempty"`
	RemoteControl     *bool                      `json:"remote_control,omitempty"`
	Extra             map[string]json.RawMessage `json:"-"`

	boolTrue     bool
	argsRejected bool
}

// ArgsRejected reports whether `args` holds an entry that is not a string; the
// raw value then stays in Extra and Args keeps only the strings.
func (t *ToolConfig) ArgsRejected() bool {
	return t != nil && t.argsRejected
}

// OrEmpty returns t, or an empty section when t is nil, so that reading a
// setting of an unconfigured tool needs no guard.
func (t *ToolConfig) OrEmpty() *ToolConfig {
	if t == nil {
		return &ToolConfig{}
	}
	return t
}

// GlobalMCPs returns the tool's allowed_global_mcps list pointer, or nil.
func (t *ToolConfig) GlobalMCPs() *[]string {
	if t == nil {
		return nil
	}
	return t.AllowedGlobalMCPs
}

// ModelConfig models an entry in tools.<name>.models / modeles, supporting
// either a bare model identifier string or {id, label, default, window}.
type ModelConfig struct {
	ID      string                     `json:"id,omitempty"`
	Label   string                     `json:"label,omitempty"`
	Default bool                       `json:"default,omitempty"`
	Window  int                        `json:"window,omitempty"`
	Bare    bool                       `json:"-"`
	Extra   map[string]json.RawMessage `json:"-"`
}

// AccountConfig models an entry under accounts.<provider> / comptes.<provider>,
// supporting boolean false, a provider object, or (for local) a slice of
// endpoint objects or {endpoints: [...]}.
type AccountConfig struct {
	Disabled         bool                       `json:"-"`
	Label            string                     `json:"label,omitempty"`
	Tools            []string                   `json:"tools,omitempty"`
	Credentials      string                     `json:"credentials,omitempty"`
	AuthFile         string                     `json:"auth_file,omitempty"`
	ZCodeCredentials string                     `json:"zcode_credentials,omitempty"`
	Config           string                     `json:"config,omitempty"`
	URL              string                     `json:"url,omitempty"`
	QuotaURL         string                     `json:"quota_url,omitempty"`
	Enabled          *bool                      `json:"enabled,omitempty"`
	KeyFile          string                     `json:"key_file,omitempty"`
	KeyFiles         []*AccountConfig           `json:"key_files,omitempty"`
	TokenFile        string                     `json:"token_file,omitempty"`
	EnvVar           string                     `json:"env_var,omitempty"`
	EnvFile          string                     `json:"env_file,omitempty"`
	Whitelist        []string                   `json:"whitelist,omitempty"`
	Binary           string                     `json:"binary,omitempty"`
	BaseURL          string                     `json:"base_url,omitempty"`
	StatusURL        string                     `json:"status_url,omitempty"`
	ProviderID       string                     `json:"provider_id,omitempty"`
	AccountKey       string                     `json:"account_key,omitempty"`
	ColdStartMarginS *float64                   `json:"cold_start_margin_s,omitempty"`
	Endpoints        []*AccountConfig           `json:"endpoints,omitempty"`
	Extra            map[string]json.RawMessage `json:"-"`

	boolTrue      bool
	sliceForm     bool
	stringForm    bool
	legacyKeyFile bool
}

// keyFileName is the name the key file setting was read under: an older binary
// reads only `cle_fichier` for some providers, so it is written back as it was.
func (a *AccountConfig) keyFileName() string {
	if a.legacyKeyFile {
		return "cle_fichier"
	}
	return "key_file"
}

// LocalEndpoints returns the configured local endpoints regardless of whether
// accounts.local was written as a single object, a slice, or {endpoints}.
func (a *AccountConfig) LocalEndpoints() []*AccountConfig {
	if a == nil || a.Disabled {
		return nil
	}
	if len(a.Endpoints) > 0 {
		return a.Endpoints
	}
	if a.sliceForm {
		return nil
	}
	return []*AccountConfig{a}
}
