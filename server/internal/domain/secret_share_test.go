package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestDecideSecretShare(t *testing.T) {
	sender := SecretShareParty{SessionID: 1, OwnerUserID: 7, Open: true, InThread: true}
	peer := SecretShareParty{SessionID: 2, OwnerUserID: 7, Open: true, InThread: true}
	with := func(p SecretShareParty, edit func(*SecretShareParty)) SecretShareParty {
		edit(&p)
		return p
	}
	cases := []struct {
		name      string
		sender    SecretShareParty
		recipient SecretShareParty
		want      SecretShareAnswer
		code      apiv3.RefusalCode
	}{
		{"same owner, both in thread and open", sender, peer, SecretShareFree, ""},
		{"recipient of another owner", sender, with(peer, func(p *SecretShareParty) { p.OwnerUserID = 8 }), SecretShareApproval, ""},
		{"recipient without a known owner", sender, with(peer, func(p *SecretShareParty) { p.OwnerUserID = 0 }), SecretShareApproval, ""},
		{"recipient acting for a team", sender, with(peer, func(p *SecretShareParty) { p.ActsForTeam = true }), SecretShareApproval, ""},
		{"sender without an owner to ask", with(sender, func(p *SecretShareParty) { p.OwnerUserID = 0 }), peer, SecretShareRefused, apiv3.CodeSecretShareNeedsApproval},
		{"sender outside the thread", with(sender, func(p *SecretShareParty) { p.InThread = false }), peer, SecretShareRefused, apiv3.CodeSecretShareRefused},
		{"sender ended", with(sender, func(p *SecretShareParty) { p.Open = false }), peer, SecretShareRefused, apiv3.CodeSecretShareRefused},
		{"recipient outside the thread", sender, with(peer, func(p *SecretShareParty) { p.InThread = false }), SecretShareRefused, apiv3.CodeSecretShareRefused},
		{"recipient ended", sender, with(peer, func(p *SecretShareParty) { p.Open = false }), SecretShareRefused, apiv3.CodeSecretShareRefused},
		{"to itself", sender, sender, SecretShareRefused, apiv3.CodeSecretShareRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, refusal := DecideSecretShare(tc.sender, tc.recipient)
			if got != tc.want {
				t.Fatalf("answer = %q, want %q", got, tc.want)
			}
			if tc.code == "" {
				if refusal != nil {
					t.Fatalf("refusal = %+v, want none", refusal)
				}
				return
			}
			if refusal == nil || refusal.Status != 409 || refusal.Code != tc.code || refusal.Why == "" || refusal.WhatToDo == "" {
				t.Fatalf("refusal = %+v, want 409 %s with why and what_to_do", refusal, tc.code)
			}
		})
	}
}

func TestDecideSecretShareDoesNotRevealWhetherASessionExists(t *testing.T) {
	sender := SecretShareParty{SessionID: 1, OwnerUserID: 7, Open: true, InThread: true}
	_, unknown := DecideSecretShare(sender, SecretShareParty{SessionID: 2})
	_, stranger := DecideSecretShare(sender, SecretShareParty{SessionID: 2, OwnerUserID: 9, Open: true})
	if unknown.Why != stranger.Why || unknown.Code != stranger.Code || unknown.WhatToDo != stranger.WhatToDo {
		t.Fatalf("unknown = %+v, stranger = %+v", unknown, stranger)
	}
}

func TestSecretShareRecipient(t *testing.T) {
	if id, refusal := SecretShareRecipient([]int64{5}); refusal != nil || id != 5 {
		t.Fatalf("id = %d, refusal = %+v", id, refusal)
	}
	for _, requested := range [][]int64{nil, {5, 6}, {0}, {-1}} {
		if _, refusal := SecretShareRecipient(requested); refusal == nil || refusal.Code != apiv3.CodeSecretShareRefused {
			t.Errorf("%v: refusal = %+v", requested, refusal)
		}
	}
}

func TestSecretShareLabelNeverCarriesTheValue(t *testing.T) {
	if refusal := CheckSecretShareLabel("the key is hunter22", "hunter22\n"); refusal == nil {
		t.Fatal("a label quoting the value must be refused")
	}
	if refusal := CheckSecretShareLabel("deploy key", "hunter22"); refusal != nil {
		t.Fatalf("refusal = %+v", refusal)
	}
	label := "deploy key"
	if got := SecretSharedPlaceholder(12, &label); got != "[Secret entrusted to session 12: deploy key]" {
		t.Fatalf("placeholder = %q", got)
	}
}

func TestSecretWaitingBodySaysWhereToClaimAndNeverTheValue(t *testing.T) {
	sec := &DeliverySecret{SecretID: 4, FromSession: true, ExpiresAt: time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)}
	body := SecretWaitingBody("alice@box", 9, sec)
	for _, want := range []string{"alice@box", "odea secret-use 9 4 --program <path> (or --to-file <path>)", "2026-12-30T10:00:00Z"} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %q, missing %q", body, want)
		}
	}
	sec.Erased = true
	if got := SecretWaitingBody("alice@box", 9, sec); strings.Contains(got, "secret-use") {
		t.Errorf("an erased secret must not offer a claim: %q", got)
	}
}

func TestSecretGoneRefusalSaysWhy(t *testing.T) {
	seen := map[string]bool{}
	for _, reason := range []string{"delivered", "timeout", "message_deleted"} {
		refusal := SecretGoneRefusal(&reason)
		if refusal.Status != 410 || refusal.Code != apiv3.CodeExpired {
			t.Fatalf("%s: %+v", reason, refusal)
		}
		seen[refusal.Why] = true
	}
	if len(seen) != 3 {
		t.Fatalf("each reason needs its own why, got %d", len(seen))
	}
}
