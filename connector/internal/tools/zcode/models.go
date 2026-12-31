// The catalog lists the `builtinModelIds` of the ENTITLED providers (a key in the vault, never its value), as `providerId/modelId`.
// No static fallback: without a built-in or a vault the catalog is empty and the tool cannot choose a model.
// Each entry's window comes from `modelRules` of the same built-in.
package zcode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"odea/connector/internal/contract"
)

func (z *ZCode) CatalogModels() []contract.CatalogModel {
	if l := contract.ConfModels(z.conf); l != nil {
		return l
	}
	builtin := os.Getenv("ZCODE_BUILTIN_PROVIDER_CONFIG_FILE")
	if builtin == "" {
		builtin = defaultBuiltin()
	}
	out := builtinCatalog(builtin, defaultVault)
	fallback := settingsModel()
	for i := range out {
		// the model set in the CLI config is the one the tool serves without a choice —
		// marked when it is in the catalog, never guessed
		if out[i].ID == fallback {
			out[i].Default = true
		}
	}
	return out
}

// Rules are MERGED in file order: a later rule that sets contextWindow overwrites the generic default. `modelMatch` is matched
// against the WHOLE identifier, case-insensitively, as zcode.cjs does (unanchored, a revision 48 rule gave GLM-5.4 200,000 instead
// of 1,000,000). An unreadable regex is skipped.
func rulesWindow(rules []modelRule, modelId string) int {
	window := 0
	for _, r := range rules {
		if r.ModelMatch == "" {
			continue
		}
		re, err := regexp.Compile("(?i)^(?:" + r.ModelMatch + ")$")
		if err != nil || !re.MatchString(modelId) {
			continue
		}
		if r.Config.Properties.ContextWindow > 0 {
			window = r.Config.Properties.ContextWindow
		}
	}
	return window
}

func builtinCatalog(builtinFile string, vault VaultPath) []contract.CatalogModel {
	if builtinFile == "" {
		return nil
	}
	b, err := os.ReadFile(builtinFile)
	if err != nil {
		return nil
	}
	var f builtinFilePath
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	keys := map[string]bool{}
	if vault == nil {
		vault = defaultVault
	}
	if raw, err := os.ReadFile(vault()); err == nil {
		var vaultMap map[string]json.RawMessage
		if json.Unmarshal(raw, &vaultMap) == nil {
			for k := range vaultMap {
				keys[k] = true
			}
		}
	}
	var entitleds []string
	rules := map[string][]string{}
	for _, r := range f.Config.ProviderConfigRules.ProviderRules {
		if r.ProviderID == "" || !entitleProvider(keys, r.ProviderID) {
			continue
		}
		entitleds = append(entitleds, r.ProviderID)
		rules[r.ProviderID] = r.Config.BuiltinModelIDs
	}
	sort.Strings(entitleds)
	var out []contract.CatalogModel
	for _, pid := range entitleds {
		for _, m := range rules[pid] {
			if len(out) >= contract.MaxModels {
				return out
			}
			out = append(out, contract.CatalogModel{
				ID:     pid + "/" + m,
				Window: rulesWindow(f.Config.ModelConfigRules.ModelRules, m)})
		}
	}
	return out
}

func settingsModel() string {
	raw, err := os.ReadFile(filepath.Join(configFolder(), "config.json"))
	if err != nil {
		return ""
	}
	var r struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	return r.Model
}
