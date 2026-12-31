package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
	"odea/shared/keyfingerprint"
)

const entrustedSampleKey = "planted-test-key-0123456789abcdef"

type entrustableCase struct {
	account  ToolAccount
	owner    int64
	machine  MachineLastSeen
	machines []MachineSnapshot
}

func (sample entrustableCase) check() (string, []string, *Refusal) {
	return CheckKeyEntrustable(sample.account, sample.owner, sample.machine, sample.machines)
}

func entrustableSample(t *testing.T) entrustableCase {
	t.Helper()
	identity, ok := keyfingerprint.Identity("anthropic", entrustedSampleKey)
	if !ok {
		t.Fatal("no identity for the sample key")
	}
	acc := managedAccount("")
	acc.OwnerUserID = 3
	acc.CredentialCustody = CredentialCustodyExternalTool
	acc.Capabilities = []byte(`{"machines":{"devbox":{"key":"` + identity + `","entrusts_key":true}}}`)
	injects := linkedInstallation(injectsAnthropic)
	return entrustableCase{
		account: acc, owner: 3, machine: MachineLastSeen{ID: 9, Name: "devbox"},
		machines: []MachineSnapshot{{ID: 9, Name: "devbox", Installations: []Installation{injects}}},
	}
}

func TestCheckKeyEntrustable(t *testing.T) {
	identity, stops, refusal := entrustableSample(t).check()
	if refusal != nil || identity == "" || len(stops) != 0 {
		t.Fatalf("identity=%q stops=%v refusal=%v", identity, stops, refusal)
	}
	for name, change := range map[string]func(*entrustableCase){
		"someone else's subscription": func(f *entrustableCase) { f.owner = 4 },
		"already kept by Odea":        func(f *entrustableCase) { f.account.CredentialCustody = CredentialCustodyOdeaManaged },
		"provider without a formula":  func(f *entrustableCase) { f.account.Provider = "other" },
		"machine without the key":     func(f *entrustableCase) { f.machine.Name = "laptop" },
		"no tool can receive it": func(f *entrustableCase) {
			f.machines[0].Installations = []Installation{linkedInstallation(refusesAPIKeys)}
		},
	} {
		changed := entrustableSample(t)
		change(&changed)
		if _, _, refusal := changed.check(); refusal == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckEntrustmentAnswerOnceAndInTime(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	open := CredentialEntrustment{State: apiv3.CredentialEntrustmentPending, ExpiresAt: now.Add(time.Minute)}
	if refusal := CheckEntrustmentAnswer(open, now); refusal != nil {
		t.Fatal(refusal)
	}
	used, late := open, open
	used.State = apiv3.CredentialEntrustmentDone
	late.ExpiresAt = now
	if CheckEntrustmentAnswer(used, now) == nil || CheckEntrustmentAnswer(late, now) == nil {
		t.Fatal("a used or expired request was answered")
	}
}

func TestOnlyTheOwnerClickingAnswers(t *testing.T) {
	agent := Actor{Kind: ActorSession, UserID: 3, SessionID: 5}
	if CheckEntrustmentAnswerer(agent) == nil || CheckEntrustmentAnswerer(Actor{Kind: ActorMachine, UserID: 3}) == nil {
		t.Fatal("an agent or a machine answered")
	}
	if CheckEntrustmentAsker(Actor{Kind: ActorOperator, UserID: 3}) == nil || CheckEntrustmentAsker(agent) != nil {
		t.Fatal("only a session asks")
	}
}

func TestCheckEntrustedKeyArrival(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	actionID, owner := int64(11), int64(3)
	approved := CredentialEntrustment{
		OwnerUserID: owner, MachineID: 9, ActionID: &actionID, AnsweredBy: &owner,
		State: apiv3.CredentialEntrustmentApproved, ExpiresAt: now.Add(time.Minute),
	}
	action := Action{ID: actionID, Type: apiv3.ActionAccountCredentialEntrust, State: ActionStateInProgress}
	machine := Actor{Kind: ActorMachine, MachineID: 9, UserID: owner}
	if refusal := CheckEntrustedKeyArrival(approved, action, machine, now); refusal != nil {
		t.Fatal(refusal)
	}
	for name, change := range map[string]func(*CredentialEntrustment, *Action, *Actor){
		"another machine": func(_ *CredentialEntrustment, _ *Action, a *Actor) { a.MachineID = 10 },
		"another action":  func(_ *CredentialEntrustment, a *Action, _ *Actor) { a.ID = 12 },
		"no approval": func(r *CredentialEntrustment, _ *Action, _ *Actor) {
			r.State, r.AnsweredBy = apiv3.CredentialEntrustmentPending, nil
		},
		"used twice": func(r *CredentialEntrustment, _ *Action, _ *Actor) { r.State = apiv3.CredentialEntrustmentDone },
		"expired":    func(r *CredentialEntrustment, _ *Action, _ *Actor) { r.ExpiresAt = now },
	} {
		request, opened, actor := approved, action, machine
		change(&request, &opened, &actor)
		if CheckEntrustedKeyArrival(request, opened, actor, now) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestEntrustedKeyMustBeTheDeclaredOne(t *testing.T) {
	identity, _ := keyfingerprint.Identity("anthropic", entrustedSampleKey)
	right, _ := NewAPIKey(entrustedSampleKey)
	other, _ := NewAPIKey(entrustedSampleKey + "x")
	if refusal := CheckEntrustedKeyIdentity("Anthropic", identity, right); refusal != nil {
		t.Fatal(refusal)
	}
	refusal := CheckEntrustedKeyIdentity("anthropic", identity, other)
	if refusal == nil || strings.Contains(refusal.Error(), entrustedSampleKey) {
		t.Fatalf("refusal = %v: another key is refused without being quoted", refusal)
	}
}

func TestEntrustmentLineKeepsNamesInert(t *testing.T) {
	line := EntrustmentLine(CredentialEntrustment{State: apiv3.CredentialEntrustmentPending}, "Work` **bold**", "devbox")
	if !strings.Contains(line, "`Work **bold**`") {
		t.Fatalf("line = %q", line)
	}
}

func TestKeyEntrustMachinesOffersOnlyMachinesThatCanSend(t *testing.T) {
	facts := entrustableSample(t)
	declared := ReadCapabilities(facts.account.Capabilities).Machines
	machines := append(facts.machines, MachineSnapshot{Name: "laptop"})
	if got := KeyEntrustMachines(facts.account, declared, machines); !slices.Equal(got, []string{"devbox"}) {
		t.Fatalf("machines = %v", got)
	}
	if got := KeyEntrustMachines(managedAccount(CredentialStateValid), declared, machines); got != nil {
		t.Fatalf("a key Odea holds is offered again: %v", got)
	}
}
