package domain

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// The code reads these properties and never branches on a tool name.
type ToolCatalogEntry struct {
	Tool          string            `json:"tool"`
	Name          string            `json:"name"`
	FreeNoAccount bool              `json:"free_no_account"`
	Install       map[string]string `json:"install"`
	DocURL        string            `json:"doc_url"`
}

type ToolCatalog []ToolCatalogEntry

//go:embed tool_catalog.json
var toolCatalogJSON []byte

// A malformed embed is a build defect: it panics at first use rather than serving a wrong guide.
func DefaultToolCatalog() ToolCatalog {
	cat, err := ParseToolCatalog(toolCatalogJSON)
	if err != nil {
		panic(err)
	}
	return cat
}

func ParseToolCatalog(raw []byte) (ToolCatalog, error) {
	var doc struct {
		Tools []ToolCatalogEntry `json:"tools"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("tool catalog: %w", err)
	}
	seen := map[string]bool{}
	for _, e := range doc.Tools {
		id := strings.ToLower(strings.TrimSpace(e.Tool))
		if id == "" || strings.TrimSpace(e.Name) == "" {
			return nil, fmt.Errorf("tool catalog: entry %q needs a tool and a name", e.Tool)
		}
		if seen[id] {
			return nil, fmt.Errorf("tool catalog: duplicate tool %q", e.Tool)
		}
		seen[id] = true
	}
	return ToolCatalog(doc.Tools), nil
}

func (c ToolCatalog) Entry(tool string) (ToolCatalogEntry, bool) {
	for _, name := range []string{tool, NormalizeToolAlias(tool)} {
		key := strings.ToLower(strings.TrimSpace(name))
		for _, e := range c {
			if strings.ToLower(e.Tool) == key {
				return e, true
			}
		}
	}
	return ToolCatalogEntry{}, false
}
