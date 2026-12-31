package zcode

import (
	"slices"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type detachedEngine struct{ *fakeEngine }

func (detachedEngine) Detached() bool { return true }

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

// Its scope waits for the last conversation, even one not yet in the engine.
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
	if _, err := z.Terminate(contract.TerminateTarget{Job: first.Job, StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 0 || len(first.Scopes) != 2 {
		t.Fatalf("asked %v, recorded %v", *asked, first.Scopes)
	}
}
