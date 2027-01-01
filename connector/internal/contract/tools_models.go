package contract

import (
	"strings"

	"odea/connector/internal/config"
)

type SubCapabilities interface {
	Modes(id string, ctx any) []string
}

// Identifiers in the tool's dialect, at most MaxModels; the connector declares them and checks them again at spawn.
// Dynamic when the tool allows it, the static fallback otherwise.
type ModelCatalog interface {
	CatalogModels() []CatalogModel
}

// Provider of the single account this installation uses ("": none, or several).
// Rules that depend on the account stay keyed by its provider.
type AccountProvider interface {
	WireAccountProvider(provider string)
}

// MultiAccountCatalog: optional, without capability: the models of one account,
// without mutating a shared provider slot on the adapter.
type MultiAccountCatalog interface {
	CatalogModelsForAccount(spec AccountCatalogSpec) []CatalogModel
}

type CatalogReader interface {
	ContextWindow(model string) int
	IsRetired(tool, model string) bool
	FallbackModels(tool string) []CatalogModel
	QuotaScope(tool, model, provider string) string
}

type CatalogConsumer interface {
	WireCatalog(CatalogReader)
}

type ParallelAccounts interface {
	SupportsParallelAccounts() bool
}

func ToolSupportsParallelAccounts(t Tool) bool {
	if p, ok := t.(ParallelAccounts); ok {
		return p.SupportsParallelAccounts()
	}
	return false
}

// MaxModelWindow: the bound of the declared window, the same as the server
// route (`FENETRE_MODELE_MAX` of `domain/lancement.py`) — beyond it, the
// whole declaration would be refused with a 422.
const MaxModelWindow = 100_000_000

// Static fallback catalogue from the config (keys models or modeles): a bare string or {id, label?, default?, window?}, as on the server.
func ConfModels(conf *config.ToolConfig) []CatalogModel {
	if conf == nil || len(conf.Models) == 0 {
		return nil
	}
	var out []CatalogModel
	for _, m := range conf.Models {
		id := cleanModel(m.ID)
		if id == "" {
			continue
		}
		if m.Bare {
			out = append(out, CatalogModel{ID: id})
			continue
		}
		window := 0
		if m.Window >= 1 && m.Window <= MaxModelWindow {
			window = m.Window
		}
		out = append(out, CatalogModel{
			ID:      id,
			Label:   strings.TrimSpace(Truncate(m.Label, MaxModelLabel)),
			Default: m.Default,
			Window:  window,
		})
	}
	return out
}

// cleanModel: an identifier in the dialect of the server route (1 to 100
// characters, bounds of `ModeleIn` / `sessions.modele`).
func cleanModel(s string) string {
	return Truncate(strings.TrimSpace(s), 100)
}
