package keyfingerprint

import "testing"

func TestTheIdentitiesAlreadyDeclaredDoNotChange(t *testing.T) {
	for provider, want := range map[string]string{
		"anthropic":  "anthropic:api:dad900cc30d8dbee",
		"google":     "google:api:b5fee7f0dcef508d",
		"openrouter": "openrouter:key:d79a134e830cca9f",
		"mistral":    "mistral:key:d79a134e830cca9f",
	} {
		if got, ok := Identity(provider, "test-key-0001"); !ok || got != want {
			t.Errorf("Identity(%q) = %q, %v, want %q", provider, got, ok, want)
		}
	}
}

func TestAProviderOutsideTheTableHasNoIdentity(t *testing.T) {
	for _, provider := range []string{"kilo", "requesty", "xai", ""} {
		if got, ok := Identity(provider, "test-key-0001"); ok || Known(provider) {
			t.Errorf("Identity(%q) = %q, want none", provider, got)
		}
	}
}
