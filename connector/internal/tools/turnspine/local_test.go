package turnspine

import "testing"

func TestLocalSubscriptionRule(t *testing.T) {
	t.Parallel()
	const provider = "local"
	const model = "ep0/demo-7b"
	if !IsLocal(provider) || IsLocal("openrouter") || IsLocal("") {
		t.Fatal("IsLocal")
	}
	if got := ModelPrefix(model); got != "ep0" {
		t.Fatalf("ModelPrefix(%q) = %q, want the endpoint's id", model, got)
	}
	if !ServesModel(provider, model) {
		t.Fatal("a local subscription serves its endpoint's models")
	}
	if ServesModel("openrouter", model) {
		t.Fatal("openrouter must not serve the local endpoint's model")
	}
	if !ServesModel("openrouter", "openrouter/google/gemma-4-26b-a4b-it:free") {
		t.Fatal("openrouter serves its own models")
	}
	if got := OdeaProvider(provider, model); got != LocalProvider {
		t.Fatalf("OdeaProvider(%q, %q) = %q, want %q", provider, model, got, LocalProvider)
	}
	if got := OdeaProvider("openrouter", "openrouter/google/gemma-4-26b-a4b-it:free"); got != "openrouter" {
		t.Fatalf("OdeaProvider = %q, want openrouter", got)
	}
	if got := OdeaProvider("", model); got != "ep0" {
		t.Fatalf("no subscription named: the prefix is all we have: %q", got)
	}
}
