package domain

import (
	"slices"
	"strings"
)

type DeclaredModelWindow struct {
	ID     string
	Window int
}

type ResolvedWindow struct {
	Value       *int
	Source      string
	Reliability string
	Note        string
}

func ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	return ActiveModelCatalog().ResolveContextWindow(model, explicitMax, declared)
}

func (c *ModelCatalog) ResolveContextWindow(model string, explicitMax *int, declared []DeclaredModelWindow) ResolvedWindow {
	if explicitMax != nil && *explicitMax > 0 {
		val := *explicitMax
		return ResolvedWindow{
			Value:       &val,
			Source:      "adapter",
			Reliability: string(CatalogReliabilityObserved),
		}
	}
	trimmed := strings.TrimSpace(model)
	if win, ok := c.lookupDeclaredWindow(trimmed, declared); ok {
		val := win
		return ResolvedWindow{
			Value:  &val,
			Source: "connector",
		}
	}
	if match, ok := c.index().ContextWindow(trimmed); ok {
		val := match.Window.Tokens
		return ResolvedWindow{
			Value:       &val,
			Source:      string(match.Source),
			Reliability: string(match.Window.Reliability),
			Note:        match.Window.Source,
		}
	}
	note := ""
	if trimmed != "" {
		note = "unknown window (neither measured, catalogued, nor matched by a known family)"
	}
	return ResolvedWindow{Note: note}
}

func (c *ModelCatalog) lookupDeclaredWindow(model string, declared []DeclaredModelWindow) (int, bool) {
	if model == "" || len(declared) == 0 {
		return 0, false
	}
	idx := c.index()
	shapes := idx.LookupShapes(model)
	var closest []int
	for _, decl := range declared {
		if decl.Window < 1 || decl.ID == "" {
			continue
		}
		declShapes := idx.LookupShapes(decl.ID)
		for modelRank, shape := range shapes {
			declRank := slices.Index(declShapes, shape)
			if declRank < 0 {
				continue
			}
			nameRank := 1
			if strings.EqualFold(strings.TrimSpace(decl.ID), model) {
				nameRank = 0
			}
			rank := []int{nameRank, modelRank, declRank, decl.Window}
			if closest == nil || slices.Compare(rank, closest) < 0 {
				closest = rank
			}
			break
		}
	}
	if closest == nil {
		return 0, false
	}
	return closest[len(closest)-1], true
}
