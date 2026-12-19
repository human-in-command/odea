package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestClosedListsAndActorKinds(t *testing.T) {
	t.Parallel()

	kinds := AllEventKinds()
	if len(kinds) != 34 {
		t.Fatalf("AllEventKinds len = %d, want 34", len(kinds))
	}
	seen := make(map[EventKind]bool, len(kinds))
	for _, k := range kinds {
		if !k.Valid() {
			t.Fatalf("EventKind %q reported invalid", k)
		}
		if seen[k] {
			t.Fatalf("duplicate EventKind %q", k)
		}
		seen[k] = true
	}

	actorCases := []struct {
		raw  string
		want EventActorKind
		ok   bool
	}{
		{"agent", EventActorAgent, true},
		{"human", EventActorHuman, true},
		{"humain", EventActorHuman, true},
		{"operateur", EventActorHuman, true},
		{"operator", EventActorHuman, true},
		{"gateway", EventActorGateway, true},
		{"passerelle", EventActorGateway, true},
		{"system", EventActorSystem, true},
		{"systeme", EventActorSystem, true},
		{"server", "", false},
		{"connector", "", false},
		{"agora", "", false},
		{"activity", "", false},
	}
	for _, tc := range actorCases {
		got, ok := ParseEventActorKind(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("ParseEventActorKind(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDecodeAndEncodeAllEventKinds(t *testing.T) {
	t.Parallel()

	samples := []struct {
		kind    string
		raw     string
		content string
		caused  string
		want    EventKind
	}{
		{"ouverture", `{"qui":"alice@m","avec":["bob@m"],"hors":true}`, "", "", EventKindOpened},
		{"fermeture", `{"par":"operateur","qui":"louis@m","conclusion":"done"}`, "", "", EventKindClosed},
		{"closed_cold", `{"jours":21}`, "", "", EventKindClosedCold},
		{"closed_no_agent", `{"reason":"no_agent","wakeups":[{"number":7,"start":"Morning"}]}`, "", "", EventKindClosedNoAgent},
		{"reouverture", `{"qui":"louis@m","motif":"follow-up"}`, "", "", EventKindReopened},
		{"renommage", `{"qui":"louis@m","ancien":"A","nouveau":"B"}`, "", "", EventKindRenamed},
		{"but", `{"qui":"louis@m","but":"Ship PR 1"}`, "", "", EventKindGoal},
		{"mandat", `{"qui":"louis@m"}`, "", "", EventKindMandate},
		{"invitation", `{"par":"relais","ancienne":"a@m#1","releve":"a@m#2","handoff_id":9}`, "", "", EventKindInvited},
		{"jointure", `{"by":"launch","who":"op@a","invited":"w@m#1"}`, "", "", EventKindJoined},
		{"retrait", `{"by":"availability","removed":"w@m","team":"core"}`, "", "", EventKindRemoved},
		{"depart", `{"qui":{"nom":"a@m"},"raison":"done"}`, "", "", EventKindLeft},
		{"invite_pending", `{"invite_id":1,"agent_name":"x","owner_name":"y","requester_handle":"z@m"}`, "", "", EventKindInvitePending},
		{"invite_approved", `{"invite_id":1,"action":"lend_team","agent_name":"x","owner_name":"y"}`, "", "", EventKindInviteApproved},
		{"invite_refused", `{"invite_id":1,"action":"refuse","agent_name":"x","owner_name":"y"}`, "", "", EventKindInviteRefused},
		{"gateway_proposal", `{"proposal_id":3,"action":"rearm","name":"Guest","duration_h":24,"requester":"a@m"}`, "", "", EventKindGatewayProposal},
		{"gateway_proposal_decided", `{"proposal_id":3,"action":"rearm","state":"approved","name":"Guest","decided_by":"op@a"}`, "", "", EventKindGatewayProposalDecided},
		{"lancement", `{"qui":"op@a","role":"dev"}`, "", "", EventKindLaunch},
		{"lancement_fait", `{"machine":"m1"}`, "", "", EventKindLaunchDone},
		{"lancement_echec", `{"raison":"timeout","machine":"m1"}`, "", "", EventKindLaunchFailed},
		{"fin_demandee", `{"qui":"op@a","session":"s#1"}`, "", "", EventKindEndRequested},
		{"fin_faite", `{"session":"s#1"}`, "", "", EventKindEndDone},
		{"fin_echec", `{"session":"s#1","raison":"busy"}`, "", "", EventKindEndFailed},
		{"end_warned", `{"session":"s#1","minutes":30}`, "", "", EventKindEndWarned},
		{"demande_retiree", `{"qui":"op@a","demande":12,"raison":"done"}`, "", "", EventKindRequestWithdrawn},
		{"question_close", `{"qui":"op@a","demande":12}`, "", "", EventKindQuestionClosed},
		{"question_reminder", `{"request_id":12,"remind_at":"2026-12-18T13:00:00Z"}`, "", "", EventKindQuestionReminder},
		{"reveil", `{"quoi":"pose","n":4,"qui":"op@a","texte":"Ping","cadence":"1h"}`, "", "", EventKindWake},
		{"attente_tour", `{"session":"a@m#1","message_ids":[1,2]}`, "", "", EventKindWaitingTurn},
		{"secret_for_human", `{"secret_id":5,"label":"API Key","qui":"a@m"}`, "", "", EventKindSecretForHuman},
		{"document", `{"qui":"a@m","titre":"Spec","version":2}`, "", "", EventKindDocument},
		{"bloc_statut", `{"qui":"op@a","extrait":"Intro","statut":"retenu","libelle":"Kept","bloc":1}`, "", "", EventKindBlockStatus},
		{"bloc_remarque", `{"qui":"op@a","extrait":"Intro","bloc":1}`, "", "", EventKindBlockRemark},
		{"document_remarque", `{"qui":"op@a","titre":"Spec"}`, "", "", EventKindDocumentRemark},
	}

	covered := make(map[EventKind]bool, len(samples))
	for _, tc := range samples {
		ev, err := DecodeThreadEvent(tc.kind, json.RawMessage(tc.raw), tc.content, tc.caused)
		if err != nil {
			t.Fatalf("DecodeThreadEvent(%s) unexpected error: %v", tc.kind, err)
		}
		if ev.Kind() != tc.want {
			t.Fatalf("DecodeThreadEvent(%s).Kind() = %q, want %q", tc.kind, ev.Kind(), tc.want)
		}
		covered[ev.Kind()] = true

		encKind, encBytes, err := EncodeThreadEvent(ev)
		if err != nil {
			t.Fatalf("EncodeThreadEvent(%s) error: %v", tc.want, err)
		}
		if encKind != tc.want {
			t.Fatalf("EncodeThreadEvent(%s) kind = %q", tc.want, encKind)
		}
		roundTrip, err := DecodeThreadEvent(string(encKind), encBytes, "", "")
		if err != nil {
			t.Fatalf("round-trip DecodeThreadEvent(%s) error: %v", tc.want, err)
		}
		if roundTrip.Kind() != tc.want {
			t.Fatalf("round-trip kind = %q, want %q", roundTrip.Kind(), tc.want)
		}
	}

	for _, k := range AllEventKinds() {
		if !covered[k] {
			t.Fatalf("EventKind %q missing from decode/encode coverage test", k)
		}
	}
}

func TestDecodeThreadEventActorOperateurAndFailures(t *testing.T) {
	t.Parallel()

	ev, err := DecodeThreadEvent("closed", json.RawMessage(`{"par":"operateur","qui":"louis@m"}`), "", "")
	if err != nil {
		t.Fatalf("decode closed: %v", err)
	}
	ce := ev.(ClosedEvent)
	if ce.Actor.Kind != EventActorHuman || ce.Actor.Name != "louis@m" {
		t.Fatalf("actor = %+v, want {human louis@m}", ce.Actor)
	}

	if _, err := DecodeThreadEvent("unknown_event", nil, "hello", ""); !errors.Is(err, ErrUnknownEventKind) {
		t.Fatalf("expected ErrUnknownEventKind, got %v", err)
	}
	if _, err := DecodeThreadEvent("reopened", nil, "Thread reopened.", "op@a"); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for missing motif, got %v", err)
	}
	if _, err := DecodeThreadEvent("renamed", json.RawMessage(`{"qui":"op@a","acces":"libre"}`), "", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for access rename, got %v", err)
	}
	if _, err := DecodeThreadEvent("wake", nil, "Wakeup #1 scheduled for 2026-12-04T14:07:21Z.", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for scheduled wake prose, got %v", err)
	}
}
