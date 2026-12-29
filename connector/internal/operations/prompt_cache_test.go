package operations

import (
	"testing"

	"odea/connector/internal/grammar"
)

func TestSpawnAndHandoffCacheTTLFlag(t *testing.T) {
	gram, err := grammar.Embedded()
	if err != nil {
		t.Fatalf("grammar.Embedded: %v", err)
	}

	raw, err := gram.Validate("spawn", []byte(`{"thread":42,"machine":"workstation","role":"Dev","cache_ttl":"5m"}`))
	if err != nil {
		t.Fatalf("spawn --cache-ttl 5m: %v", err)
	}
	body, _, _, err := buildLaunchRequest(A(raw), nil, false)
	if err != nil || body.PromptCacheTTL != "5m" {
		t.Fatalf("buildLaunchRequest = (%q, %v), want 5m", body.PromptCacheTTL, err)
	}

	raw, err = gram.Validate("spawn", []byte(`{"thread":42,"machine":"workstation","role":"Dev"}`))
	if err != nil {
		t.Fatalf("spawn unset: %v", err)
	}
	body, _, _, err = buildLaunchRequest(A(raw), nil, false)
	if err != nil || body.PromptCacheTTL != "" {
		t.Fatalf("buildLaunchRequest unset = (%q, %v), want empty", body.PromptCacheTTL, err)
	}

	if _, err := gram.Validate("spawn", []byte(`{"thread":42,"machine":"workstation","role":"Dev","cache_ttl":"2h"}`)); err == nil {
		t.Fatal("expected grammar refusal for --cache-ttl 2h")
	}

	hraw, err := gram.Validate("handoff", []byte(`{"session":"abcde","cache_ttl":"default"}`))
	if err != nil {
		t.Fatalf("handoff --cache-ttl default: %v", err)
	}
	hbody := HandoffBody(A(hraw))
	if hbody == nil || hbody.PromptCacheTTL != "default" {
		t.Fatalf("HandoffBody = %+v, want prompt_cache_ttl=default", hbody)
	}
}
