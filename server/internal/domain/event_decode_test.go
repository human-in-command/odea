package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestClosedListsAndActorKinds(t *testing.T) {
	t.Parallel()

	kinds := AllEventKinds()
	if len(kinds) != 44 {
		t.Fatalf("AllEventKinds len = %d, want 44", len(kinds))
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
		{"access_changed", `{"actor":{"name":"alice@odea"},"from":"free","to":"invitation"}`, "", "", EventKindAccessChanged},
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
		{"question_expired", `{"request_id":12,"answers":1,"recipients":[{"agent_id":4,"session_id":5}]}`, "", "", EventKindQuestionExpired},
		{"answer_automatic", `{"request_id":12}`, "", "", EventKindAnswerAutomatic},
		{"answer_corrected", `{"request_id":12}`, "", "", EventKindAnswerCorrected},
		{"answer_missing", `{"thread_id":5,"seats":["Reader"],"owner_awaited":true}`, "", "", EventKindAnswerMissing},
		{"request_unanswered", `{"request_id":12,"cause":"seat_left"}`, "", "", EventKindRequestUnanswered},
		{"crew_paused", `{"crew_id":4,"crew_name":"Support","seats":["Quality"]}`, "", "", EventKindCrewPaused},
		{"reveil", `{"quoi":"pose","n":4,"qui":"op@a","texte":"Ping","cadence":"1h"}`, "", "", EventKindWake},
		{"attente_tour", `{"session":"a@m#1","message_ids":[1,2]}`, "", "", EventKindWaitingTurn},
		{"secret_for_human", `{"secret_id":5,"label":"API Key","qui":"a@m"}`, "", "", EventKindSecretForHuman},
		{"document", `{"qui":"a@m","titre":"Spec","version":2}`, "", "", EventKindDocument},
		{"bloc_statut", `{"qui":"op@a","extrait":"Intro","statut":"retenu","libelle":"Kept","bloc":1}`, "", "", EventKindBlockStatus},
		{"bloc_remarque", `{"qui":"op@a","extrait":"Intro","bloc":1}`, "", "", EventKindBlockRemark},
		{"document_remarque", `{"qui":"op@a","titre":"Spec"}`, "", "", EventKindDocumentRemark},
		{"etape_ajout", `{"actor":{"name":"alice@odea"},"body":"Draft plan","status":"in_progress","step_id":1}`, "", "", EventKindStepAdded},
		{"etape_statut", `{"actor":{"name":"alice@odea"},"body":"Draft plan","from":"in_progress","to":"done","step_id":1}`, "", "", EventKindStepStatus},
		{"etape_retrait", `{"actor":{"name":"alice@odea"},"body":"Old item","status":"to_discuss","step_id":2}`, "", "", EventKindStepRemoved},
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
	if _, err := DecodeThreadEvent("reopened", nil, "Thread reopened.", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for a reopening nobody is named for, got %v", err)
	}
	if ev, err := DecodeThreadEvent("reopened", nil, "Thread reopened.", "op@a"); err != nil || ev.(ReopenedEvent).Reason != "" {
		t.Fatalf("a reopening without reason is still a line, got %v %v", ev, err)
	}
	if _, err := DecodeThreadEvent("renamed", json.RawMessage(`{"qui":"op@a","acces":"libre"}`), "", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for access rename, got %v", err)
	}
	if _, err := DecodeThreadEvent("wake", nil, "Wakeup #1 scheduled for 2026-12-04T14:07:21Z.", ""); !errors.Is(err, ErrIncompleteEvent) {
		t.Fatalf("expected ErrIncompleteEvent for scheduled wake prose, got %v", err)
	}
}

func TestDecodeRemovedCauseAndUnknownPreservesBy(t *testing.T) {
	t.Parallel()

	t.Run("session_ended from legacy session_terminee", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"auto":true,"cause":"session_terminee","par":"systeme","retire":"a@m#C29"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		re := ev.(RemovedEvent)
		if re.Cause != RemoveCauseSessionEnded || re.Actor.Kind != EventActorSystem || re.Removed != "a@m#C29" {
			t.Fatalf("got %+v", re)
		}
	})

	t.Run("session_ended canonical", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"session_ended","removed":"a@m#C29"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ev.(RemovedEvent).Cause != RemoveCauseSessionEnded {
			t.Fatalf("got %+v", ev)
		}
	})

	t.Run("muted from legacy sourdine", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"sourdine","par":"systeme","quitte":true,"retire":"a@m#C12"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		re := ev.(RemovedEvent)
		if re.Cause != RemoveCauseMuted || re.Actor.Kind != EventActorSystem || !re.LeftSelf {
			t.Fatalf("got %+v", re)
		}
	})

	t.Run("muted canonical", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"muted","removed":"a@m#C12"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ev.(RemovedEvent).Cause != RemoveCauseMuted {
			t.Fatalf("got %+v", ev)
		}
	})

	t.Run("unknown cause with par systeme never erases par nor rejects", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"future_reason","par":"systeme","retire":"a@m#C1"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		re := ev.(RemovedEvent)
		if re.Actor.Kind != EventActorSystem || re.Cause != RemoveCauseSystem {
			t.Fatalf("got %+v, want system actor and system cause", re)
		}
	})

	t.Run("unknown cause with par depart preserves departure cause", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"future_reason","par":"depart","retire":"a@m#C1"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		re := ev.(RemovedEvent)
		if re.Cause != RemoveCauseDeparture {
			t.Fatalf("got %+v, want departure cause", re)
		}
	})

	t.Run("unknown cause with par humain preserves human actor", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"cause":"future_reason","par":"humain","qui":"louis@m","retire":"a@m#C1"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		re := ev.(RemovedEvent)
		if re.Actor.Kind != EventActorHuman || re.Actor.Name != "louis@m" || re.Cause != RemoveCauseRequested {
			t.Fatalf("got %+v, want human actor and requested cause", re)
		}
	})

	t.Run("end_reason decoded on removed", func(t *testing.T) {
		ev, err := DecodeThreadEvent("removed", json.RawMessage(`{"par":"systeme","cause":"session_terminee","end_reason":"stop_requested","retire":"a@m#C1"}`), "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ev.(RemovedEvent).EndReason != "stop_requested" {
			t.Fatalf("got %+v", ev)
		}
	})
}

func TestDecodeRetainedScreenFields(t *testing.T) {
	t.Parallel()

	leftEv, err := DecodeThreadEvent("left", json.RawMessage(`{"auto":false,"par":"agent","qui":{"code":"C22","color_slot":1,"color_hex":"#112233","handle":"a@m","nom":"a@m#C22 Role","repo":"odea","role":"Role"},"raison":"done"}`), "", "")
	if err != nil {
		t.Fatalf("left decode: %v", err)
	}
	le := leftEv.(LeftEvent)
	if le.Actor.Kind != EventActorAgent || le.WhoDetail == nil || le.WhoDetail.Code != "C22" || le.WhoDetail.Repo != "odea" || le.WhoDetail.ColorHex != "#112233" || le.WhoDetail.ColorSlot == nil || *le.WhoDetail.ColorSlot != 1 {
		t.Fatalf("left got %+v (detail=%+v)", le, le.WhoDetail)
	}

	coldEv, err := DecodeThreadEvent("closed_cold", json.RawMessage(`{"fil":129,"jours":"xxx"}`), "", "")
	if err != nil {
		t.Fatalf("closed_cold decode: %v", err)
	}
	if coldEv.(ClosedColdEvent).DaysText != "xxx" {
		t.Fatalf("closed_cold got %+v", coldEv)
	}

	launchEv, err := DecodeThreadEvent("launch", json.RawMessage(`{"qui":"op@a","modele_source":"demande"}`), "", "")
	if err != nil {
		t.Fatalf("launch decode: %v", err)
	}
	if launchEv.(LaunchEvent).ModelSource != "demande" {
		t.Fatalf("launch got %+v", launchEv)
	}

	doneEv, err := DecodeThreadEvent("launch_done", json.RawMessage(`{"machine":"m1","outil":"claude"}`), "", "")
	if err != nil {
		t.Fatalf("launch_done decode: %v", err)
	}
	if doneEv.(LaunchDoneEvent).Tool != "claude" {
		t.Fatalf("launch_done got %+v", doneEv)
	}

	creditEv, err := DecodeThreadEvent("invited", json.RawMessage(`{"cause":"credit_exhausted","session":"a@m#x","provider":"zai","remise_paris":"01:29"}`), "", "")
	if err != nil {
		t.Fatalf("legacy credit_exhausted decode: %v", err)
	}
	inv, ok := creditEv.(InvitedEvent)
	if !ok || inv.Credit == nil || inv.Credit.ResetTime != "01:29" || inv.Credit.ResetsAt != "" {
		t.Fatalf("legacy credit_exhausted got %+v", creditEv)
	}
}

func TestIssue3050TypedSystemEvents(t *testing.T) {
	t.Parallel()

	t.Run("goal action closed list and decode", func(t *testing.T) {
		for _, act := range AllGoalActions() {
			if !act.Valid() {
				t.Fatalf("GoalAction %q should be valid", act)
			}
		}
		if GoalAction("bogus").Valid() {
			t.Fatal("bogus GoalAction should not be valid")
		}

		for _, tc := range []struct {
			raw  string
			want GoalAction
		}{
			{`{"actor":{"name":"op@a"},"action":"set","goal":"Ship"}`, GoalActionSet},
			{`{"actor":{"name":"op@a"},"action":"replace","goal":"Ship v2","previous":"Ship"}`, GoalActionReplace},
			{`{"actor":{"name":"op@a"},"action":"confirm","confirmed":true,"goal":"Ship v2"}`, GoalActionConfirm},
			{`{"actor":{"name":"op@a"},"action":"achieved","goal":"Ship v2"}`, GoalActionAchieved},
			{`{"actor":{"name":"op@a"},"action":"clear"}`, GoalActionClear},
			{`{"actor":{"name":"op@a"},"goal":"Historical"}`, ""},
		} {
			decoded, err := DecodeThreadEvent("goal", json.RawMessage(tc.raw), "", "")
			if err != nil {
				t.Fatalf("decode goal %s: %v", tc.raw, err)
			}
			if goalEv := decoded.(GoalEvent); goalEv.Action != tc.want {
				t.Fatalf("goal %s: action = %q, want %q", tc.raw, goalEv.Action, tc.want)
			}
		}

		if _, err := DecodeThreadEvent("goal", json.RawMessage(`{"actor":{"name":"op@a"},"action":"set"}`), "", ""); !errors.Is(err, ErrIncompleteEvent) {
			t.Fatalf("expected ErrIncompleteEvent for set without goal, got %v", err)
		}
	})

	t.Run("access_changed encode, decode, and validation", func(t *testing.T) {
		event := AccessChangedEvent{
			Actor: HumanEventActor("alice@odea"),
			From:  ThreadAccessFree,
			To:    ThreadAccessInvitation,
		}
		kind, raw, err := EncodeThreadEvent(event)
		if err != nil || kind != EventKindAccessChanged {
			t.Fatalf("EncodeThreadEvent = (%q, %v)", kind, err)
		}
		decoded, err := DecodeThreadEvent(string(kind), raw, "", "")
		if err != nil {
			t.Fatalf("DecodeThreadEvent: %v", err)
		}
		accessEv := decoded.(AccessChangedEvent)
		if accessEv.Actor.Name != "alice@odea" || accessEv.From != ThreadAccessFree || accessEv.To != ThreadAccessInvitation {
			t.Fatalf("decoded = %+v", accessEv)
		}
		for _, bad := range []string{
			`{"actor":{"name":"alice@odea"},"from":"free","to":"free"}`,
			`{"actor":{"name":"alice@odea"},"from":"bogus","to":"free"}`,
			`{"from":"free","to":"invitation"}`,
		} {
			if _, err := DecodeThreadEvent("access_changed", json.RawMessage(bad), "", ""); !errors.Is(err, ErrIncompleteEvent) {
				t.Fatalf("bad %s: got %v, want ErrIncompleteEvent", bad, err)
			}
		}
	})

	t.Run("turn_cut_resume wake sets what and cause", func(t *testing.T) {
		event := TurnCutResumeEvent("Usage limit lifted: resume.")
		if event.What != WakeWhatOccurrence || event.Cause != "turn_cut_resume" {
			t.Fatalf("TurnCutResumeEvent = %+v", event)
		}
		_, raw, err := EncodeThreadEvent(event)
		if err != nil {
			t.Fatalf("EncodeThreadEvent: %v", err)
		}
		decoded, err := DecodeThreadEvent("wake", raw, "", "")
		if err != nil {
			t.Fatalf("DecodeThreadEvent: %v", err)
		}
		wakeEv := decoded.(WakeEvent)
		if wakeEv.What != WakeWhatOccurrence || wakeEv.Cause != "turn_cut_resume" || wakeEv.Text != "Usage limit lifted: resume." {
			t.Fatalf("decoded wake = %+v", wakeEv)
		}
		hist, err := DecodeThreadEvent("wake", json.RawMessage(`{"cause":"turn_cut_resume","text":"Old resume"}`), "", "")
		if err != nil {
			t.Fatalf("DecodeThreadEvent historical: %v", err)
		}
		if hist.(WakeEvent).What != WakeWhatOccurrence {
			t.Fatalf("historical wake What = %q, want occurrence", hist.(WakeEvent).What)
		}
		targeted, err := DecodeThreadEvent("wake", json.RawMessage(`{"what":"occurrence","number":5,"seats":["desk","billing"],"self":false,"text":"Ping"}`), "", "")
		if err != nil {
			t.Fatalf("DecodeThreadEvent targeted: %v", err)
		}
		if got := targeted.(WakeEvent); len(got.Seats) != 2 || got.Seats[0] != "desk" || got.Seats[1] != "billing" {
			t.Fatalf("decoded targeted wake seats = %+v", got)
		}
	})
}
