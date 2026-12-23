package domain

import (
	"strings"
	"testing"
)

func TestMissingSubscriptionRefusalNamesSubscription(t *testing.T) {
	ref := MissingSubscriptionRefusal("claude-code", "laptop")
	if ref == nil {
		t.Fatal("expected a refusal")
	}
	if !strings.Contains(ref.Why, "no subscription connected") {
		t.Fatalf("why does not name the missing subscription: %q", ref.Why)
	}
	if !strings.Contains(ref.WhatToDo, "human owner") || !strings.Contains(ref.WhatToDo, "Subscriptions screen") {
		t.Fatalf("what_to_do does not say where to connect one: %q", ref.WhatToDo)
	}
}
