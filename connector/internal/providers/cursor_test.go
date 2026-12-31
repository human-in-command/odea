package providers

import (
	"errors"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func cursorFrom(c contract.CLIAccount, err error, journal *[]string) *Cursor {
	f := &Cursor{probe: func() (contract.CLIAccount, error) { return c, err }, cacheTTL: time.Minute,
		Journal: func(s string) { *journal = append(*journal, s) }}
	return f
}

// expire forgets the last reading.
func (f *Cursor) expire() {
	f.mu.Lock()
	f.cached = time.Time{}
	f.mu.Unlock()
}

func TestCursorConnected(t *testing.T) {
	var j []string
	f := cursorFrom(contract.CLIAccount{
		Label: "Acme Group (Enterprise)", Key: "cursor:Acme-Group:Enterprise", Subscription: "Enterprise",
	}, nil, &j)
	l, err := f.MachineAccounts()
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	c := l[0]
	if c.Provider != "cursor" || c.Label != "Acme Group (Enterprise)" || c.Type != "subscription" {
		t.Errorf("compte %+v", c)
	}
	if f.Identifier(c) != "cursor:Acme-Group:Enterprise" || f.Name() != "cursor" || f.Label() != "Cursor" {
		t.Errorf("identité %q %q %q", f.Identifier(c), f.Name(), f.Label())
	}
	if servingTools(c) != "cursor-agent" {
		t.Errorf("outils %v", servingTools(c))
	}
	if c.Conf.Subscription != "Enterprise" {
		t.Errorf("abonnement %v", c.Conf.Subscription)
	}
}

func TestCursorNotConnectedOneLogLine(t *testing.T) {
	var j []string
	f := cursorFrom(contract.CLIAccount{}, contract.ErrCLINotSignedIn, &j)
	for i := 0; i < 3; i++ {
		if l, err := f.MachineAccounts(); l != nil || err != nil {
			t.Fatal(l, err)
		}
		f.expire()
	}
	if len(j) != 1 {
		t.Errorf("journal %v", j)
	}
}

func TestCursorUnreadableOrAbsent(t *testing.T) {
	var j []string
	f := cursorFrom(contract.CLIAccount{}, errors.New("sortie illisible"), &j)
	if l, err := f.MachineAccounts(); l != nil || err != nil {
		t.Fatal(l, err)
	}
	if len(j) != 1 {
		t.Errorf("journal %v", j)
	}
	// CLI missing: no account, no noise.
	f = &Cursor{probe: func() (contract.CLIAccount, error) { return contract.CLIAccount{}, contract.ErrCLIMissing }, cacheTTL: time.Minute}
	if l, err := f.MachineAccounts(); l != nil || err != nil {
		t.Fatal(l, err)
	}
}

func TestCursorMemory(t *testing.T) {
	n := 0
	f := &Cursor{probe: func() (contract.CLIAccount, error) {
		n++
		return contract.CLIAccount{Subscription: "Pro"}, nil
	}, cacheTTL: time.Minute}
	f.MachineAccounts()
	f.MachineAccounts()
	if n != 1 {
		t.Errorf("%d sondes", n)
	}
}
