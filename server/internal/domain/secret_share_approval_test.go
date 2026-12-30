package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

var secretApprovalNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

func pendingSecretApproval() SecretShareApproval {
	return SecretShareApproval{
		SecretID: 4, ThreadID: 9, OwnerUserID: 7, SenderAgentID: 3, SenderSessionID: 1, SenderOpen: true,
		RecipientSessionID: 2, RecipientOpen: true, State: SecretShareApprovalPending, ExpiresAt: secretApprovalNow.Add(time.Minute),
	}
}

func TestOnlyThePersonSignedInAnswersASecretApproval(t *testing.T) {
	if refusal := CheckSecretApprovalAnswerer(Actor{Kind: ActorOperator, UserID: 7}); refusal != nil {
		t.Fatalf("owner refused: %+v", refusal)
	}
	for name, actor := range map[string]Actor{
		"session of the owner": {Kind: ActorSession, UserID: 7, SessionID: 1},
		"machine of the owner": {Kind: ActorMachine, UserID: 7, MachineID: 5},
		"gateway":              {Kind: ActorGateway, GatewayID: 2},
		"nobody":               {Kind: ActorOperator},
	} {
		if refusal := CheckSecretApprovalAnswerer(actor); refusal == nil || refusal.Status != 403 || refusal.Code != apiv3.CodeUIOnly {
			t.Errorf("%s: refusal = %+v", name, refusal)
		}
	}
}

func TestCheckSecretApprovalAnswer(t *testing.T) {
	if refusal := CheckSecretApprovalAnswer(pendingSecretApproval(), secretApprovalNow); refusal != nil {
		t.Fatalf("pending refused: %+v", refusal)
	}
	for _, state := range []SecretShareApprovalState{SecretShareApprovalApproved, SecretShareApprovalRefused, SecretShareApprovalExpired, SecretShareApprovalWithdrawn} {
		approval := pendingSecretApproval()
		approval.State = state
		if refusal := CheckSecretApprovalAnswer(approval, secretApprovalNow); refusal == nil || refusal.Status != 409 {
			t.Errorf("%s: refusal = %+v, want 409", state, refusal)
		}
	}
	late := pendingSecretApproval()
	late.ExpiresAt = secretApprovalNow
	if refusal := CheckSecretApprovalAnswer(late, secretApprovalNow); refusal == nil || refusal.Status != 410 {
		t.Errorf("expired: refusal = %+v, want 410", refusal)
	}
}

func TestCheckSecretApprovalRecipient(t *testing.T) {
	cases := map[SecretShareParty]bool{
		{SessionID: 2, Open: true, InThread: true}: true,
		{SessionID: 2, Open: true}:                 false,
		{SessionID: 2, InThread: true}:             false,
	}
	for party, accepted := range cases {
		if refusal := CheckSecretApprovalRecipient(party); (refusal == nil) != accepted {
			t.Errorf("%+v: refusal = %+v", party, refusal)
		}
	}
}

func TestStaleSecretApproval(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*SecretShareApproval)
		want  SecretShareApprovalState
		stale bool
	}{
		{"waiting", func(*SecretShareApproval) {}, "", false},
		{"expired", func(a *SecretShareApproval) { a.ExpiresAt = secretApprovalNow }, SecretShareApprovalExpired, true},
		{"recipient ended", func(a *SecretShareApproval) { a.RecipientOpen = false }, SecretShareApprovalWithdrawn, true},
		{"sender ended", func(a *SecretShareApproval) { a.SenderOpen = false }, "", false},
		{"already accepted", func(a *SecretShareApproval) {
			a.State, a.ExpiresAt = SecretShareApprovalApproved, secretApprovalNow
		}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			approval := pendingSecretApproval()
			tc.edit(&approval)
			if got, stale := StaleSecretApproval(approval, secretApprovalNow); got != tc.want || stale != tc.stale {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, stale, tc.want, tc.stale)
			}
		})
	}
}

func TestSecretApprovalSenderLineSaysWhatHappened(t *testing.T) {
	approval := pendingSecretApproval()
	label := "deploy key"
	approval.Note = &label
	seen := map[string]bool{}
	for state, reason := range map[SecretShareApprovalState]string{
		SecretShareApprovalRefused:   "destroyed",
		SecretShareApprovalExpired:   "timeout",
		SecretShareApprovalWithdrawn: "sessions_closed",
	} {
		line := SecretApprovalSenderLine(approval, state)
		if !strings.Contains(line, "session 2 in thread 9") || !strings.Contains(line, "destroyed and never given") {
			t.Errorf("%s: line = %q", state, line)
		}
		if got := SecretApprovalEraseReason(state); got != reason {
			t.Errorf("%s: erase reason = %q, want %q", state, got, reason)
		}
		seen[line] = true
	}
	accepted := SecretApprovalSenderLine(approval, SecretShareApprovalApproved)
	if strings.Contains(accepted, "destroyed") || !strings.Contains(accepted, "accepted by your owner") {
		t.Errorf("accepted line = %q", accepted)
	}
	if len(seen) != 3 {
		t.Fatalf("each outcome needs its own line, got %d", len(seen))
	}
}
