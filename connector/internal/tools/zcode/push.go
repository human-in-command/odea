package zcode

// Built, never replayed: the application's log is frozen and depends on the desktop.
// entitled is a presence test on the vault key names (the key only lives at the
// headers callback); the revision hashes the real path, not the content.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"odea/connector/internal/zcodevault"
)

type VaultPath func() string

func defaultVault() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".zcode", "v2", "credentials.json")
}

type builtinRule struct {
	ProviderID string `json:"providerId"`
	Config     struct {
		Access struct {
			Type        string `json:"type"`
			Mode        string `json:"mode"`
			AccountType string `json:"accountType"`
		} `json:"access"`
		BuiltinModelIDs []string `json:"builtinModelIds"`
	} `json:"config"`
}

type modelRule struct {
	ModelMatch string `json:"modelMatch"`
	Config     struct {
		Properties struct {
			ContextWindow int `json:"contextWindow"`
		} `json:"properties"`
	} `json:"config"`
}

type builtinFilePath struct {
	Revision int `json:"revision"`
	Config   struct {
		ProviderConfigRules struct {
			ProviderRules []builtinRule `json:"providerRules"`
		} `json:"providerConfigRules"`
		ModelConfigRules struct {
			ModelRules []modelRule `json:"modelRules"`
		} `json:"modelConfigRules"`
	} `json:"config"`
}

type AccountPush struct {
	Revision                    string                       `json:"revision"`
	BasedOnZCodeBuiltinRevision string                       `json:"basedOnZCodeBuiltinRevision"`
	Providers                   map[string]pushProviderEntry `json:"providers"`
	States                      map[string]pushProviderState `json:"states"`
}

type pushProviderAccess struct {
	Type     string `json:"type"`
	Entitled bool   `json:"entitled"`
}

type pushProviderEntry struct {
	Access          pushProviderAccess `json:"access"`
	BuiltinModelIDs []string           `json:"builtinModelIds,omitempty"`
}

type pushProviderState struct {
	Availability string `json:"availability"`
	Entitled     bool   `json:"entitled"`
	Current      bool   `json:"current"`
}

// current is the first entitled provider in sorted order, so it stays the same
// from one start to the next.
func BuildPush(builtinFile string, vault VaultPath) (*AccountPush, error) {
	if vault == nil {
		vault = defaultVault
	}
	// An empty path must never be read: filepath.Abs("") is the current directory.
	if builtinFile == "" {
		return nil, errors.New("ZCode built-in not found: empty path (ZCODE_BUILTIN_PROVIDER_CONFIG_FILE " +
			"missing, no file under ~/.zcode/v2/runtime)")
	}
	abs, err := filepath.Abs(builtinFile)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("ZCode built-in not found: %s", abs)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("push: unreadable built-in: %w", err)
	}
	var f builtinFilePath
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("push: invalid built-in: %w", err)
	}
	keys := map[string]bool{}
	if raw, err := os.ReadFile(vault()); err == nil {
		var vaultMap map[string]json.RawMessage
		if json.Unmarshal(raw, &vaultMap) == nil {
			for k := range vaultMap {
				keys[k] = true
			}
		}
	}
	composite := fmt.Sprintf("zcode-builtin:%d:%x", f.Revision, sha256.Sum256([]byte(abs)))
	p := &AccountPush{Revision: composite, BasedOnZCodeBuiltinRevision: composite,
		Providers: map[string]pushProviderEntry{}, States: map[string]pushProviderState{}}
	withKey := []string{}
	for _, r := range f.Config.ProviderConfigRules.ProviderRules {
		if r.ProviderID == "" || r.Config.Access.Type == "" {
			continue
		}
		entitled := entitleProvider(keys, r.ProviderID)
		entry := pushProviderEntry{
			Access: pushProviderAccess{Type: r.Config.Access.Type, Entitled: entitled},
		}
		if len(r.Config.BuiltinModelIDs) > 0 {
			entry.BuiltinModelIDs = r.Config.BuiltinModelIDs
		}
		p.Providers[r.ProviderID] = entry
		available := "unavailable"
		if entitled {
			available = "available"
			withKey = append(withKey, r.ProviderID)
		}
		p.States[r.ProviderID] = pushProviderState{
			Availability: available, Entitled: entitled, Current: false}
	}
	sort.Strings(withKey)
	if len(withKey) > 0 {
		st := p.States[withKey[0]]
		st.Current = true
		p.States[withKey[0]] = st
	}
	return p, nil
}

func barePID(pid string) string {
	for i := 0; i < len(pid); i++ {
		if pid[i] == ':' {
			return pid[i+1:]
		}
	}
	return pid
}

// The pid is read from the built-in: the engine only reads
// account-provider:<catalog providerId>:identity. oauth:active_provider carries
// the family 'zai', not the pid.
func planProviderID(builtinFile string) string {
	b, err := os.ReadFile(builtinFile)
	if err != nil {
		return ""
	}
	var f builtinFilePath
	if json.Unmarshal(b, &f) != nil {
		return ""
	}
	zhipu := []builtinRule{}
	for _, r := range f.Config.ProviderConfigRules.ProviderRules {
		if r.Config.Access.Type == "zhipu-account" {
			zhipu = append(zhipu, r)
		}
	}
	for _, want := range []func(builtinRule) bool{
		func(r builtinRule) bool {
			return r.Config.Access.Mode == "individual-coding-plan" &&
				(r.Config.Access.AccountType == zcodevault.ZaiFamily ||
					strings.Contains(r.ProviderID, zcodevault.ZaiFamily))
		},
		func(r builtinRule) bool { return r.Config.Access.Mode == "individual-coding-plan" },
		func(r builtinRule) bool { return true },
	} {
		for _, r := range zhipu {
			if want(r) {
				return r.ProviderID
			}
		}
	}
	return ""
}

// Push and model catalog decide alike, by exact name or by account prefix.
func entitleProvider(keys map[string]bool, pid string) bool {
	return keys["account-provider:coding-plan:account:"+barePID(pid)+":api-key"] ||
		vaultKeysContain(keys, pid) ||
		entitleOAuth(keys, pid)
}

// OAuth, as the engine does (measured on Windows): entitled iff the identity key
// AND the family's access_token exist. Names are tested, never values.
func entitleOAuth(keys map[string]bool, pid string) bool {
	if !keys[familyOf(pid).accessTokenEntry()] {
		return false
	}
	for _, shape := range zcodevault.IdentityShapes(pid) {
		if keys[shape] {
			return true
		}
	}
	return false
}

// The key holds an account uuid between the pid and ':api-key', unknown here:
// match the prefix.
func vaultKeysContain(keys map[string]bool, pid string) bool {
	prefix := "account-provider:coding-plan:" + pid + ":account:"
	for k := range keys {
		if len(k) > len(prefix)+8 && k[:len(prefix)] == prefix {
			if k[len(k)-len(":api-key"):] == ":api-key" {
				return true
			}
		}
	}
	return false
}
