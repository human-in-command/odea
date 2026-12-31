package turnspine

// On a local subscription the model is `<endpoint-id>/<model-id>`: the prefix is the endpoint's id, never a provider name.
// It must never be compared with LocalProvider.

import "strings"

const LocalProvider = "local"

func IsLocal(provider string) bool {
	return strings.EqualFold(strings.TrimSpace(provider), LocalProvider)
}

func ModelPrefix(model string) string {
	p, _, _ := strings.Cut(strings.TrimSpace(model), "/")
	return p
}

func ServesModel(provider, model string) bool {
	if IsLocal(provider) {
		return true
	}
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	return provider != "" && model != "" && strings.HasPrefix(model, provider+"/")
}

func OdeaProvider(provider, model string) string {
	if IsLocal(provider) {
		return LocalProvider
	}
	if p := ModelPrefix(model); p != "" {
		return p
	}
	return strings.TrimSpace(provider)
}
