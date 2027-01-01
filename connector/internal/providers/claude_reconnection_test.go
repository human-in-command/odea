package providers

import (
	"testing"

	"odea/connector/internal/contract"
)

func TestAnthropicReadableReconnection(t *testing.T) {
	c := contract.LocalAccount{Provider: "anthropic"}
	a := &Anthropic{login: fakeLoginReader{redo: func(string) string { return "reconnection needed (claude login)" }}}
	if r := a.ReadQuotasCondition(c); r != "reconnection needed (claude login)" {
		t.Fatalf("condition : %q", r)
	}
	_, err := a.ReadQuotas(c)
	if e, ok := err.(*contract.Failure); !ok || e.Reason != "reconnection needed (claude login)" {
		t.Fatalf("lecture : %v", err)
	}
}
