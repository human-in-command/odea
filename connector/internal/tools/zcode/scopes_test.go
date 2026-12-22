package zcode

import (
	"slices"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// detachedEngine: a fake engine held by a relay.
type detachedEngine struct{ *fakeEngine }

func (detachedEngine) Detached() bool { return true }

// scopeBench: two conversations of one folder in the same detached engine, whose
// scope is "odea-zcode-now"; the first one also had an engine that died before
// the second arrived.
func scopeBench(t *testing.T) (z *ZCode, first, second *launchedConversation, asked *[]string) {
	t.Helper()
	fake := detachedEngine{newFakeEngine()}
	z, _, first = holdBench(t, fake.fakeEngine)
	z.holding.build = func(SentinelConfig) (EngineHold, error) { return fake, nil }
	asked = &[]string{}
	z.holding.scopes = machine.Scopes{
		Live: func(names []string) ([]string, error) { return names, nil },
		Stop: func(names []string) ([]string, []string, error) {
			*asked = append(*asked, names...)
			return names, nil, nil
		},
	}
	first.Scopes = []string{"odea-zcode-before"}
	z.noteEngine(&persistedEngine{Folder: first.Folder, Socket: "s", SystemdUnit: "odea-zcode-now", PID: 1, Start: "1"})
	second = &launchedConversation{Job: "j2", Key: "sess_deux", Folder: first.Folder}
	z.launchedList[second.Job] = second
	if _, _, err := z.startHold(first); err != nil {
		t.Fatal(err)
	}
	return z, first, second, asked
}

// The engine is shared by the folder: its scope waits for the last conversation,
// even when the other one has not entered the engine yet.
func TestTerminateKeepsTheScopeOfASharedEngine(t *testing.T) {
	z, first, second, asked := scopeBench(t)
	if want := []string{"odea-zcode-before", "odea-zcode-now"}; !slices.Equal(first.Scopes, want) {
		t.Fatalf("recorded %v, want %v", first.Scopes, want)
	}
	if _, err := z.Terminate(contract.TerminateTarget{Job: first.Job, StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*asked, []string{"odea-zcode-before"}) {
		t.Fatalf("first end: asked %v", *asked)
	}
	if _, _, err := z.startHold(second); err != nil {
		t.Fatal(err)
	}
	if _, err := z.Terminate(contract.TerminateTarget{Job: second.Job, StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*asked, []string{"odea-zcode-before", "odea-zcode-now"}) {
		t.Fatalf("last end: asked %v", *asked)
	}
}

func TestTerminateAfterHandoffKeepsTheScopes(t *testing.T) {
	z, first, second, asked := scopeBench(t)
	second.Terminated = true
	if _, err := z.Terminate(contract.TerminateTarget{Job: first.Job}); err != nil {
		t.Fatal(err)
	}
	// ended already: a second request does not reopen the question
	if _, err := z.Terminate(contract.TerminateTarget{Job: first.Job, StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 0 || len(first.Scopes) != 2 {
		t.Fatalf("asked %v, recorded %v", *asked, first.Scopes)
	}
}
