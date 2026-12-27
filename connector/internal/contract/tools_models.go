package contract

import (
	"strings"

	"odea/connector/internal/config"
)

// SubCapabilities: optional, the sub-capabilities (`modes`) an adapter holds
// for a present capability, in its context; nil: none.
type SubCapabilities interface {
	Modes(id string, ctx any) []string
}

// ModelCatalog: optional, without capability: the models the tool
// accepts at the spawn of a session (`--model` for Claude Code, the `model`
// field of session/create for ZCode), MaxModels at most, identifiers in the
// tool's dialect — what the connector declares (field `modeles` of the
// installation) and checks again at spawn. Dynamic when the tool allows it,
// static fallback otherwise.
type ModelCatalog interface {
	CatalogModels() []CatalogModel
}

// AccountProvider: optional, without capability: the provider of the single
// subscription account this tool's installation draws on ("": none known, or
// several accounts). The connector wires it before reading the catalogue, so
// a tool that serves several providers lists the models of the account
// actually configured on this machine. Rules that depend on the account
// (zero-cost and the like) stay keyed by the account's provider.
type AccountProvider interface {
	WireAccountProvider(provider string)
}

// MultiAccountCatalog: optional, without capability: returns the model catalog
// for a specific provider (for example "opencode", "openrouter", or a local
// OpenAI-compatible provider) without mutating a single shared provider slot on
// the adapter.
type MultiAccountCatalog interface {
	CatalogModelsFor(provider string) []CatalogModel
}

// CatalogReader provides read-only model catalog resolution backed by the
// server catalog snapshot (GET /api/v3/connector/catalog).
type CatalogReader interface {
	ContextWindow(model string) int
	IsRetired(tool, model string) bool
	FallbackModels(tool string) []CatalogModel
	QuotaScope(tool, model, provider string) string
}

// CatalogConsumer is an optional adapter interface wired by the connector with
// its shared CatalogReader.
type CatalogConsumer interface {
	WireCatalog(CatalogReader)
}

// ParallelAccounts: optional, without capability: declares whether the tool
// adapter can run sessions against multiple distinct accounts in parallel on
// the same machine installation without cross-account interference.
type ParallelAccounts interface {
	SupportsParallelAccounts() bool
}

// ToolSupportsParallelAccounts reports whether t declares support for running
// multiple distinct accounts in parallel on the same machine installation.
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

// ConfModels: the catalogue set in the machine's configuration (the
// tool's section, key "models" / "modeles") — the static fallback wanted by the
// user ("at worst we will set it statically"): a bare string or a described
// entry `{id, label?, default?, window?}`, like the declaration on the server
// side (the window of the fallback can be set by hand). nil: nothing set
// (the dynamic catalogue serves).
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
