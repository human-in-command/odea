package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestEvaluateLaunchAccess(t *testing.T) {
	ended := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ready := MachineAccountAccess{State: AccessStateReady}
	external := managedAccount("")
	external.CredentialCustody = CredentialCustodyExternalTool
	with := func(change func(*ToolAccount)) ToolAccount {
		acc := external
		change(&acc)
		return acc
	}
	for _, tc := range []struct {
		name      string
		account   ToolAccount
		caps      string
		access    MachineAccountAccess
		automatic bool
		code      apiv3.RefusalCode
	}{
		{"paid API account named", external, injectsAnthropic, ready, false, ""},
		{"paid API account in the automatic choice", external, injectsAnthropic, ready, true, ""},
		{"kept by hand, automatic", with(func(acc *ToolAccount) { acc.ManualOnly = true }), injectsAnthropic, ready, true, apiv3.CodeExplicitAccountRequired},
		{"kept by hand, named", with(func(acc *ToolAccount) { acc.ManualOnly = true }), injectsAnthropic, ready, false, ""},
		{"suspended, named", with(func(acc *ToolAccount) { acc.Suspended = true }), injectsAnthropic, ready, false, SuspendedRefusal("anthropic", "opencode").Code},
		{"ended", with(func(acc *ToolAccount) { acc.EndedAt = &ended }), injectsAnthropic, ready, false, ExplicitAccountNotFoundRefusal(7).Code},
		{"tool that cannot take the key", external, refusesAPIKeys, ready, false, apiv3.CodeInvalidAccount},
		{"tool that takes no account", external, takesNothing, ready, false, apiv3.CodeInvalidAccount},
		{"connector that sends no rules", external, `{}`, ready, false, ""},
		{"managed key, no rules", managedAccount(CredentialStateValid), `{}`, ready, false, apiv3.CodeInvalidAccount},
		{"key refused there", external, injectsAnthropic, MachineAccountAccess{State: AccessStateRefused, ReasonCode: AccessReasonKeyRefusedByProvider}, false, apiv3.CodeAccountCredentialUnavailable},
		{"credit used up there", external, injectsAnthropic, MachineAccountAccess{State: AccessStateExhausted, ReasonCode: AccessReasonCreditExhausted}, false, apiv3.CodeAccountExhausted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := EvaluateLaunchAccess(LaunchAccessRequest{
				Installation: linkedInstallation(tc.caps), Account: tc.account, Access: tc.access,
				MachineName: "devbox", Automatic: tc.automatic,
			})
			if tc.code == "" && ref != nil {
				t.Fatalf("refused: %s", ref.Why)
			}
			if tc.code != "" && (ref == nil || ref.Code != tc.code || ref.WhatToDo == "") {
				t.Fatalf("refusal = %+v, want %s", ref, tc.code)
			}
		})
	}
}

func TestEveryAccessReasonIsExplained(t *testing.T) {
	unknown, _ := accessCause("")
	for _, reason := range AllAccessReasonCodes() {
		cause, whatToDo := accessCause(reason)
		if whatToDo == "" || cause == unknown && reason != AccessReasonProbeTransientError {
			t.Errorf("%s has no text of its own", reason)
		}
	}
}
