package domain

import (
	"fmt"
	"sort"
	"strings"

	"odea/shared/apiv3"
)

// buildUsageFilterOptions extracts deduplicated, sorted account, project, and
// tool options from the full pre-facet window inputs visible to the caller.
func buildUsageFilterOptions(inputs []UsageScreenSessionInput) apiv3.UsageFilterOptions {
	accountsMap := make(map[int64]string)
	projectsSet := make(map[string]struct{})
	toolsSet := make(map[string]struct{})

	for _, in := range inputs {
		if in.ToolAccountID != nil && *in.ToolAccountID > 0 {
			if _, ok := accountsMap[*in.ToolAccountID]; !ok {
				lbl := firstNonEmptyTrimmed(in.AccountLabel, in.Provider, fmt.Sprintf("#%d", *in.ToolAccountID))
				accountsMap[*in.ToolAccountID] = lbl
			}
		}
		if proj := strings.TrimSpace(in.Repository); proj != "" {
			projectsSet[proj] = struct{}{}
		}
		if tool := strings.ToLower(strings.TrimSpace(in.Tool)); tool != "" {
			toolsSet[tool] = struct{}{}
		}
	}

	accounts := make([]apiv3.UsageFilterAccountOption, 0, len(accountsMap))
	for id, lbl := range accountsMap {
		accounts = append(accounts, apiv3.UsageFilterAccountOption{ID: id, Label: lbl})
	}
	sort.Slice(accounts, func(i, j int) bool {
		li, lj := strings.ToLower(accounts[i].Label), strings.ToLower(accounts[j].Label)
		if li != lj {
			return li < lj
		}
		if accounts[i].Label != accounts[j].Label {
			return accounts[i].Label < accounts[j].Label
		}
		return accounts[i].ID < accounts[j].ID
	})

	projects := make([]string, 0, len(projectsSet))
	for p := range projectsSet {
		projects = append(projects, p)
	}
	sort.Strings(projects)

	tools := make([]string, 0, len(toolsSet))
	for t := range toolsSet {
		tools = append(tools, t)
	}
	sort.Strings(tools)

	return apiv3.UsageFilterOptions{
		Accounts: accounts,
		Projects: projects,
		Tools:    tools,
	}
}
