package zcode

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func TestLaunchHoldModelUnknownToEngine(t *testing.T) {
	fake := newFakeEngine()
	fake.key = "sess_inconnu"
	s := fakeSettings()
	fake.settings = &s
	z, _, _ := holdBench(t, fake)
	_, err := z.Launch(contract.Launch{Folder: t.TempDir(), Instruction: "Accueil", Binary: "/x/zcode",
		Model: "zai/GLM-9"})
	if err == nil {
		t.Fatal("le lancement échoue")
	}
	if !fake.a("session/close") || fake.a("session/setModel") {
		t.Fatalf("la session créée est refermée, aucun setModel : %v", fake.calls)
	}
}

func TestResumeDoesNotPassModelAgain(t *testing.T) {
	fake := newFakeEngine()
	z, l, r := holdBench(t, fake)
	r.Model = "account:zai-individual-coding-plan/GLM-5.3"
	depositMessage(t, l.unread, "Réponds juste : REPRISE")
	z.drive(l)
	if fake.howMany("session/create") != 0 {
		t.Fatal("une conversation connue se reprend, elle ne se recrée pas")
	}
	var p sessionIDParams
	_ = json.Unmarshal(fake.params["session/resume"][0], &p)
	if !reflect.DeepEqual(p, sessionIDParams{SessionID: r.Key}) {
		t.Fatalf("resume ne porte que la session : %+v", p)
	}
	if fake.a("session/setModel") {
		t.Fatal("le modèle d'une session vivante n'est pas retouché à la reprise (lot 4)")
	}
	if !r.Hold || r.Turns != 1 {
		t.Fatalf("le tour est rendu malgré tout : tenue=%v tours=%d", r.Hold, r.Turns)
	}
}

func TestSetReasoningHeld(t *testing.T) {
	fake := newFakeEngine()
	z, l, r := holdBench(t, fake)
	depositMessage(t, l.unread, "Réponds juste : À CHAUD")
	z.drive(l)
	if !r.Hold || r.Turns != 1 || len(z.TurnsInFlight()) != 0 {
		t.Fatalf("conversation tenue au repos : tenue=%v tours=%d en_vol=%v", r.Hold, r.Turns, z.TurnsInFlight())
	}
	if err := z.SetReasoning(&contract.LocalSession{Tool: Tool, Key: r.Key}, "max"); err != nil {
		t.Fatalf("PoserRaisonnement : %v", err)
	}
	var p sessionSetThoughtLevelParams
	_ = json.Unmarshal(fake.params["session/setThoughtLevel"][0], &p)
	if !reflect.DeepEqual(p, sessionSetThoughtLevelParams{SessionID: r.Key, ThoughtLevel: "max",
		PersistAsWorkspaceLastUsed: false}) {
		t.Fatalf("le niveau est posé à chaud : %+v", p)
	}
}

func TestSetReasoningRefusedNotHeld(t *testing.T) {
	fake := newFakeEngine()
	z, _, r := holdBench(t, fake)
	s := &contract.LocalSession{Tool: Tool, Key: r.Key}
	err := z.SetReasoning(s, "max")
	var refusal *contract.Refusal
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, "not held by Odea") {
		t.Fatalf("refus non tenue : %v", err)
	}
	if fake.a("session/setThoughtLevel") || fake.a("session/create") {
		t.Fatalf("aucun moteur touché : %v", fake.calls)
	}
	if d := z.SetReasoningCondition(s); !strings.Contains(d, "not held by Odea") {
		t.Fatalf("la condition dit la raison : %q", d)
	}
	adoptedOne := &contract.LocalSession{Tool: Tool, Key: "sess_adoptee"}
	if d := z.SetReasoningCondition(adoptedOne); !strings.Contains(d, "not held by Odea") {
		t.Fatalf("une adoptée aussi : %q", d)
	}
	if err := z.SetReasoning(adoptedOne, "max"); !errors.As(err, &refusal) {
		t.Fatalf("une adoptée refuse : %v", err)
	}
	if d := z.SetReasoningCondition(nil); d != "" {
		t.Fatalf("rien à dire sans session (déclaration d'installation) : %q", d)
	}
}

func TestSetReasoningEngineError(t *testing.T) {
	fake := newFakeEngine()
	fake.setLevelFailure = true
	z, l, r := holdBench(t, fake)
	depositMessage(t, l.unread, "Réponds juste : REFUS MOTEUR")
	z.drive(l)
	err := z.SetReasoning(&contract.LocalSession{Tool: Tool, Key: r.Key}, "absurde")
	var failure *contract.Failure
	if !errors.As(err, &failure) || !strings.Contains(failure.Reason, "Reasoning level not supported") {
		t.Fatalf("la cause du moteur remonte : %v", err)
	}
}

func TestSetModelLogsReasoningFallback(t *testing.T) {
	fake := newFakeEngine()
	z, _, _ := holdBench(t, fake)
	j := &testJournal{}
	z.Journal = j.write

	if err := z.setModel(fake, "sess_fb", fakeSettings(),
		"account:zai-individual-coding-plan/GLM-5.3", "medium"); err != nil {
		t.Fatalf("setModel failed: %v", err)
	}
	if len(fake.params["session/setModel"]) != 1 {
		t.Fatalf("expected 1 session/setModel call, got %d", len(fake.params["session/setModel"]))
	}
	var got sessionSetModelParams
	_ = json.Unmarshal(fake.params["session/setModel"][0], &got)
	if got.Model.Options == nil || got.Model.Options.ReasoningLevel != "low" {
		t.Fatalf("expected non-escalating fallback to low, got %+v", got.Model)
	}
	if j.with(`reasoning level "medium" not offered`) != 1 ||
		j.with(`falling back to "low"`) != 1 ||
		j.with("highest allowed level at or below requested") != 1 {
		t.Fatalf("expected fallback and reason in journal, got: %v", j.lines)
	}
}

func TestSetModelLevelOnlyLogsReasoningFallback(t *testing.T) {
	fake := newFakeEngine()
	z, _, _ := holdBench(t, fake)
	j := &testJournal{}
	z.Journal = j.write

	if err := z.setModel(fake, "sess_lvl", fakeSettings(), "", "medium"); err != nil {
		t.Fatalf("setModel failed: %v", err)
	}
	if len(fake.params["session/setThoughtLevel"]) != 1 {
		t.Fatalf("expected 1 session/setThoughtLevel call, got %d", len(fake.params["session/setThoughtLevel"]))
	}
	var got sessionSetThoughtLevelParams
	_ = json.Unmarshal(fake.params["session/setThoughtLevel"][0], &got)
	if got.ThoughtLevel != "low" {
		t.Fatalf("expected non-escalating fallback to low, got %+v", got)
	}
	if j.with(`reasoning level "medium" not offered`) != 1 ||
		j.with(`falling back to "low"`) != 1 ||
		j.with("highest allowed level at or below requested") != 1 {
		t.Fatalf("expected fallback and reason in journal, got: %v", j.lines)
	}
}

func TestSetModelNoFallbackLogForDefaultOrAllowed(t *testing.T) {
	fake := newFakeEngine()
	z, _, _ := holdBench(t, fake)
	j := &testJournal{}
	z.Journal = j.write

	if err := z.setModel(fake, "sess_def", fakeSettings(),
		"account:zai-individual-coding-plan/GLM-5.3", ""); err != nil {
		t.Fatalf("setModel default failed: %v", err)
	}
	if err := z.setModel(fake, "sess_ok", fakeSettings(),
		"account:zai-individual-coding-plan/GLM-5.3", "high"); err != nil {
		t.Fatalf("setModel allowed failed: %v", err)
	}
	if j.with("falling back") != 0 {
		t.Fatalf("unexpected fallback log for default/allowed levels: %v", j.lines)
	}
}
