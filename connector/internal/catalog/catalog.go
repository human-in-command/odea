package catalog

import (
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
	"odea/shared/modellookup"
)

type Snapshot struct {
	index *modellookup.Index
}

func NewSnapshot(resp apiv3.ModelCatalogResponse) *Snapshot {
	return &Snapshot{index: modellookup.NewIndex(resp)}
}

func (s *Snapshot) Version() string {
	if s == nil {
		return ""
	}
	return s.index.Version()
}

func (s *Snapshot) ContextWindow(model string) int {
	if s == nil {
		return 0
	}
	match, ok := s.index.ContextWindow(model)
	if !ok {
		return 0
	}
	return validWindow(match.Window.Tokens)
}

func (s *Snapshot) IsRetired(tool, model string) bool {
	if s == nil {
		return false
	}
	return s.index.IsRetired(tool, model)
}

func (s *Snapshot) FallbackModels(tool string) []contract.CatalogModel {
	if s == nil {
		return nil
	}
	spec, ok := s.index.Tool(tool)
	if !ok {
		return nil
	}
	rawIDs := spec.FallbackModels
	if len(rawIDs) == 0 && spec.DefaultModel != "" {
		rawIDs = []string{spec.DefaultModel}
	}
	if len(rawIDs) == 0 {
		return nil
	}
	out := make([]contract.CatalogModel, 0, len(rawIDs))
	seen := make(map[string]bool, len(rawIDs))
	for _, rawID := range rawIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		low := strings.ToLower(id)
		if seen[low] || s.index.IsRetired(tool, id) {
			continue
		}
		seen[low] = true
		entry := contract.CatalogModel{
			ID:      id,
			Label:   formatDisplayLabel(s.index.DisplayName(id)),
			Default: spec.DefaultModel != "" && strings.EqualFold(id, spec.DefaultModel),
			Window:  s.ContextWindow(id),
		}
		out = append(out, entry)
		if len(out) >= contract.MaxModels {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Snapshot) QuotaScope(tool, modelID, provider string) string {
	if s == nil {
		return ""
	}
	return s.index.QuotaScope(tool, modelID, provider)
}

func formatDisplayLabel(displayName string) string {
	if strings.TrimSpace(displayName) == "" {
		return ""
	}
	return strings.TrimSpace(contract.Truncate(strings.Join(strings.Fields(displayName), " "), contract.MaxModelLabel))
}

func validWindow(tokens int) int {
	if tokens < 1 || tokens > contract.MaxModelWindow {
		return 0
	}
	return tokens
}
