package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestHumanAddressHelpersAndActorHandle(t *testing.T) {
	t.Parallel()

	if got := FormatHumanHandle("alice"); got != "alice@odea" {
		t.Fatalf("FormatHumanHandle(\"alice\") = %q, want alice@odea", got)
	}
	if got := FormatHumanHandle("   "); got != "" {
		t.Fatalf("FormatHumanHandle(blank) = %q, want empty", got)
	}
	if !IsHumanAddressSuffix("odea") || !IsHumanAddressSuffix(" ODEA ") {
		t.Fatal("IsHumanAddressSuffix must match odea case-insensitively")
	}
	if IsHumanAddressSuffix("agora") {
		t.Fatal("IsHumanAddressSuffix must not match legacy agora suffix")
	}

	op := Actor{Kind: ActorOperator, UserLogin: "alice"}
	if got := op.Handle(); got != "alice@odea" {
		t.Fatalf("ActorOperator.Handle() = %q, want alice@odea", got)
	}

	tp := ThreadParticipant{AgentName: "alice", AgentType: "human", MachineName: "agora"}
	if got := tp.Handle(); got != "alice@odea" {
		t.Fatalf("ThreadParticipant.Handle() = %q, want alice@odea", got)
	}
}

func TestValidateMachineNameReservesOdea(t *testing.T) {
	t.Parallel()

	for _, reserved := range []string{"odea", "ODEA", " Odea "} {
		if _, ref := ValidateMachineName(reserved); ref == nil || ref.Status != 422 || ref.Code != apiv3.CodeInvalidMachine {
			t.Fatalf("ValidateMachineName(%q) = %+v, want 422 %s", reserved, ref, apiv3.CodeInvalidMachine)
		}
	}
	for _, allowed := range []string{"agora", "workstation-1"} {
		got, ref := ValidateMachineName(allowed)
		if ref != nil || got != allowed {
			t.Fatalf("ValidateMachineName(%q) = (%q, %+v), want (%q, nil)", allowed, got, ref, allowed)
		}
	}
}
