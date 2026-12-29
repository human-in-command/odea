package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type CacheLifetimeInput struct {
	Tool        string
	Provider    string
	Access      ToolAccountType
	Requested   CacheWriteTTL
	LastWrite5m int64
	LastWrite1h int64
}

func IsPromptCacheChoice(choice CacheWriteTTL) bool {
	return choice == CacheWriteTTL5m || choice == CacheWriteTTL1h
}

func ParsePromptCacheChoice(raw string) (CacheWriteTTL, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case string(CacheWriteTTL5m):
		return CacheWriteTTL5m, true
	case string(CacheWriteTTL1h):
		return CacheWriteTTL1h, true
	default:
		return "", false
	}
}

func (c *ModelCatalog) SessionCacheLifetime(in CacheLifetimeInput) apiv3.SessionCacheLifetime {
	if in.LastWrite1h > 0 || in.LastWrite5m > 0 {
		measured := CacheWriteTTL5m
		if in.LastWrite1h > 0 {
			measured = CacheWriteTTL1h
		}
		out := sessionCacheChoice(apiv3.CacheLifetimeMeasured, measured)
		if IsPromptCacheChoice(in.Requested) && in.Requested != measured {
			out.Requested = cacheLifetimeForChoice(in.Requested)
		}
		return out
	}
	provider, _ := c.Provider(in.Provider)
	spec := provider.PromptCache[in.Access]
	if c.cacheChoiceOffered(in.Tool, spec, in.Requested) {
		return sessionCacheChoice(apiv3.CacheLifetimeRequested, in.Requested)
	}
	if spec.Usual != nil {
		return apiv3.SessionCacheLifetime{Origin: apiv3.CacheLifetimeUsual, Lifetime: cloneCacheLifetime(spec.Usual)}
	}
	return apiv3.SessionCacheLifetime{Origin: apiv3.CacheLifetimeUnknown}
}

func (c *ModelCatalog) OfferedPromptCacheChoices(toolName, providerName string, access ToolAccountType) []apiv3.PromptCacheChoice {
	tool, _ := c.Tool(toolName)
	provider, _ := c.Provider(providerName)
	spec := provider.PromptCache[access]
	if tool.PromptCache == nil || len(spec.Choices) == 0 {
		return nil
	}
	var out []apiv3.PromptCacheChoice
	for _, ch := range spec.Choices {
		if slices.Contains(tool.PromptCache.Choices, ch) {
			out = append(out, apiv3.PromptCacheChoice(ch))
		}
	}
	return out
}

func (c *ModelCatalog) SubscriptionPromptCacheChoices(providerName string, access ToolAccountType, preferredTool string, connectedTools []string) []apiv3.PromptCacheChoice {
	provider, _ := c.Provider(providerName)
	spec := provider.PromptCache[access]
	if len(spec.Choices) == 0 {
		return nil
	}
	tools := c.candidateToolsForSubscription(providerName, preferredTool, connectedTools)
	if len(tools) == 0 {
		return nil
	}
	var out []apiv3.PromptCacheChoice
	for _, ch := range spec.Choices {
		for _, toolName := range tools {
			if c.cacheChoiceOffered(toolName, spec, ch) {
				out = append(out, apiv3.PromptCacheChoice(ch))
				break
			}
		}
	}
	return out
}

func (c *ModelCatalog) candidateToolsForSubscription(providerName, preferredTool string, connectedTools []string) []string {
	if trimmed := strings.TrimSpace(preferredTool); trimmed != "" {
		return []string{trimmed}
	}
	if len(connectedTools) > 0 {
		return connectedTools
	}
	var native []string
	for name, spec := range c.Tools {
		if !spec.Disabled && strings.EqualFold(spec.NativeProvider, providerName) {
			native = append(native, name)
		}
	}
	return native
}

func (c *ModelCatalog) CheckSubscriptionPromptCacheChoice(providerName string, access ToolAccountType, preferredTool string, connectedTools []string, raw string) (CacheWriteTTL, *Refusal) {
	choice, ok := ParsePromptCacheChoice(raw)
	if !ok {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Prompt cache duration %q is not valid.", strings.TrimSpace(raw)),
			"Choose 5m, 1h, or leave empty for tool default.",
			apiv3.FieldProblem{Name: "prompt_cache_ttl", Problem: "must be 5m, 1h, or empty"},
		)
	}
	if choice == "" {
		return "", nil
	}
	offered := c.SubscriptionPromptCacheChoices(providerName, access, preferredTool, connectedTools)
	if slices.Contains(offered, apiv3.PromptCacheChoice(choice)) {
		return choice, nil
	}
	if len(offered) == 0 {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("This subscription (%s, %s) does not allow choosing a prompt cache duration.", providerName, access),
			"Leave the prompt cache duration unset (tool default).",
			apiv3.FieldProblem{Name: "prompt_cache_ttl", Problem: "not supported by this subscription or its tool"},
		)
	}
	return "", InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("Prompt cache duration %q is not allowed for this subscription (%s, %s); allowed: %s.", choice, providerName, access, joinPromptCacheChoices(offered)),
		fmt.Sprintf("Choose one of: %s, or leave empty for tool default.", joinPromptCacheChoices(offered)),
		apiv3.FieldProblem{Name: "prompt_cache_ttl", Problem: "not allowed for this subscription"},
	)
}

func (c *ModelCatalog) ResolveLaunchPromptCacheTTL(toolName, providerName string, access ToolAccountType, requestedRaw string, accountDefault CacheWriteTTL) (CacheWriteTTL, *Refusal) {
	if strings.TrimSpace(requestedRaw) != "" {
		choice, ok := ParsePromptCacheChoice(requestedRaw)
		if !ok {
			return "", InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Prompt cache duration %q is not valid.", strings.TrimSpace(requestedRaw)),
				"Choose 5m or 1h, or omit --cache-ttl for the subscription or tool default.",
				apiv3.FieldProblem{Name: "prompt_cache_ttl", Problem: "must be 5m or 1h"},
			)
		}
		if !c.promptCacheOfferedFor(toolName, providerName, access, choice) {
			return "", c.promptCacheRefusal(toolName, providerName, access, choice)
		}
		return choice, nil
	}
	if IsPromptCacheChoice(accountDefault) && c.promptCacheOfferedFor(toolName, providerName, access, accountDefault) {
		return accountDefault, nil
	}
	return "", nil
}

func LaunchPromptCacheSelection(requestedRaw string, resolved CacheWriteTTL) PromptCacheSelection {
	switch {
	case resolved == "":
		return PromptCacheSelection{}
	case strings.TrimSpace(requestedRaw) != "":
		return PromptCacheSelection{TTL: resolved, Origin: apiv3.PromptCacheOriginSession}
	}
	return PromptCacheSelection{TTL: resolved, Origin: apiv3.PromptCacheOriginSubscription}
}

func (c *ModelCatalog) ResolveHandoffPromptCacheTTL(toolName, providerName string, access ToolAccountType, requestedRaw string, previous PromptCacheSelection, accountDefault CacheWriteTTL) (PromptCacheSelection, *Refusal) {
	trimmed := strings.TrimSpace(requestedRaw)
	if strings.EqualFold(trimmed, "default") {
		return PromptCacheSelection{}, nil
	}
	if trimmed != "" {
		ttl, refusal := c.ResolveLaunchPromptCacheTTL(toolName, providerName, access, trimmed, "")
		return LaunchPromptCacheSelection(trimmed, ttl), refusal
	}
	if previous.Origin == apiv3.PromptCacheOriginSession && IsPromptCacheChoice(previous.TTL) && c.promptCacheOfferedFor(toolName, providerName, access, previous.TTL) {
		return previous, nil
	}
	ttl, refusal := c.ResolveLaunchPromptCacheTTL(toolName, providerName, access, "", accountDefault)
	return LaunchPromptCacheSelection("", ttl), refusal
}

func (c *ModelCatalog) promptCacheOfferedFor(toolName, providerName string, access ToolAccountType, choice CacheWriteTTL) bool {
	provider, _ := c.Provider(providerName)
	return c.cacheChoiceOffered(toolName, provider.PromptCache[access], choice)
}

func (c *ModelCatalog) promptCacheRefusal(toolName, providerName string, access ToolAccountType, choice CacheWriteTTL) *Refusal {
	tool, _ := c.Tool(toolName)
	provider, _ := c.Provider(providerName)
	spec := provider.PromptCache[access]
	offered := c.OfferedPromptCacheChoices(toolName, providerName, access)
	var why, what string
	switch {
	case tool.PromptCache == nil || !slices.Contains(tool.PromptCache.Choices, choice):
		why = fmt.Sprintf("Tool %q does not allow requesting a %s prompt cache duration.", strings.TrimSpace(toolName), choice)
		what = "Drop --cache-ttl or choose a tool that supports requesting a prompt cache duration."
	case len(spec.Choices) == 0:
		why = fmt.Sprintf("Subscription (%s, %s) does not allow choosing a prompt cache duration.", strings.TrimSpace(providerName), access)
		what = "Drop --cache-ttl to use the tool default."
	default:
		why = fmt.Sprintf("Prompt cache duration %q is not allowed for %s on %s (%s); allowed: %s.", choice, strings.TrimSpace(toolName), strings.TrimSpace(providerName), access, joinPromptCacheChoices(offered))
		what = fmt.Sprintf("Choose one of: %s, or drop --cache-ttl.", joinPromptCacheChoices(offered))
	}
	return InvalidInput(
		apiv3.CodeInvalidField,
		why,
		what,
		apiv3.FieldProblem{Name: "prompt_cache_ttl", Problem: "not allowed for this tool or subscription"},
	)
}

func joinPromptCacheChoices(choices []apiv3.PromptCacheChoice) string {
	parts := make([]string, len(choices))
	for i, c := range choices {
		parts[i] = string(c)
	}
	return strings.Join(parts, ", ")
}

func (c *ModelCatalog) cacheChoiceOffered(toolName string, spec ProviderCacheSpec, choice CacheWriteTTL) bool {
	tool, _ := c.Tool(toolName)
	return tool.PromptCache != nil && slices.Contains(tool.PromptCache.Choices, choice) && slices.Contains(spec.Choices, choice)
}

func cacheLifetimeForChoice(choice CacheWriteTTL) *apiv3.CacheLifetime {
	minutes := 5
	if choice == CacheWriteTTL1h {
		minutes = 60
	}
	return &apiv3.CacheLifetime{Precision: apiv3.CachePrecisionFixed, Minutes: minutes}
}

func sessionCacheChoice(origin apiv3.CacheLifetimeOrigin, choice CacheWriteTTL) apiv3.SessionCacheLifetime {
	return apiv3.SessionCacheLifetime{
		Origin:   origin,
		Lifetime: cacheLifetimeForChoice(choice),
	}
}

func cloneCacheLifetime(lifetime *apiv3.CacheLifetime) *apiv3.CacheLifetime {
	if lifetime == nil {
		return nil
	}
	clone := *lifetime
	return &clone
}
