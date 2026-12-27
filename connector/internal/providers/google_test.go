package providers

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/config"
)

func TestGoogleMachineAccountsWithJetskiState(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "agy")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("placeholder\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "installation_id"), []byte("656cdafc-7e44-408f-99a0-dc1239333f6c\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	g := &Google{conf: &config.AccountConfig{}, home: home, fetchUsage: agyUsage}
	if accounts, err := g.MachineAccounts(); err != nil || len(accounts) != 0 {
		t.Fatalf("expected 0 accounts without state file, got %+v err=%v", accounts, err)
	}

	// Modern agy builds store state in jetski_state.pbtxt without antigravity-oauth-token.
	if err := os.WriteFile(filepath.Join(dir, "jetski_state.pbtxt"), []byte("state"), 0o600); err != nil {
		t.Fatal(err)
	}
	accounts, err := g.MachineAccounts()
	if err != nil || len(accounts) != 1 {
		t.Fatalf("expected 1 account with jetski_state.pbtxt, got %+v err=%v", accounts, err)
	}
	if got := g.Identifier(accounts[0]); got != "google:antigravity:656cdafc-7e44-408f-99a0-dc1239333f6c" {
		t.Fatalf("unexpected identifier: %q", got)
	}
}

func TestGoogleMachineAccountsCrossMachineIdentityFromStatus(t *testing.T) {
	setupMachine := func(instID, emailOut string, calls *int) (*Google, string) {
		home := t.TempDir()
		bin := filepath.Join(home, ".local", "bin", "agy")
		if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bin, []byte("placeholder\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(home, ".gemini", "antigravity-cli")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "installation_id"), []byte(instID+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "jetski_state.pbtxt"), []byte("state"), 0o600); err != nil {
			t.Fatal(err)
		}
		return &Google{
			conf: &config.AccountConfig{},
			home: home,
			fetchStatus: func(string) (string, error) {
				*calls++
				return emailOut, nil
			},
		}, bin
	}

	var callsA, callsB int
	gA, _ := setupMachine("11111111-1111-1111-1111-111111111111", "Signed in as Alice.User@Example.com (Google OAuth).\n", &callsA)
	gB, _ := setupMachine("22222222-2222-2222-2222-222222222222", "Signed in as alice.user@example.com (Google OAuth).\n", &callsB)

	accsA, err := gA.MachineAccounts()
	if err != nil || len(accsA) != 1 {
		t.Fatalf("machine A accounts = %+v err=%v", accsA, err)
	}
	accsB, err := gB.MachineAccounts()
	if err != nil || len(accsB) != 1 {
		t.Fatalf("machine B accounts = %+v err=%v", accsB, err)
	}
	idA, idB := gA.Identifier(accsA[0]), gB.Identifier(accsB[0])
	if !strings.HasPrefix(idA, "google:antigravity:user:") || idA != idB {
		t.Fatalf("cross-machine keys must match and use user digest: idA=%q idB=%q", idA, idB)
	}
	if strings.Contains(strings.ToLower(idA), "alice") || strings.Contains(strings.ToLower(idA), "example") {
		t.Fatalf("identifier must not expose raw email: %q", idA)
	}

	if _, err := gA.MachineAccounts(); err != nil || callsA != 1 {
		t.Fatalf("expected status cache hit (callsA=%d, err=%v)", callsA, err)
	}

	var callsC int
	gC, _ := setupMachine("33333333-3333-3333-3333-333333333333", "Signed in as bob@example.com (Google OAuth).\n", &callsC)
	accsC, err := gC.MachineAccounts()
	if err != nil || len(accsC) != 1 || gC.Identifier(accsC[0]) == idA {
		t.Fatalf("distinct email must yield distinct key: %+v err=%v", accsC, err)
	}

	var callsOut int
	gOut, _ := setupMachine("44444444-4444-4444-4444-444444444444", "", &callsOut)
	gOut.fetchStatus = func(string) (string, error) {
		return "Error: not signed in; run 'agy login' to sign in\n", errors.New("exit status 1")
	}
	if accsOut, err := gOut.MachineAccounts(); err != nil || len(accsOut) != 0 {
		t.Fatalf("signed-out status must yield 0 accounts, got %+v err=%v", accsOut, err)
	}
}

func TestAgyQuotas(t *testing.T) {
	output := "Gemini Models\tWeekly Limit Remaining\t96%\t2026-11-28T12:28:18Z\n" +
		"Gemini Models\tFive Hour Limit Remaining\t71.5%\t2026-11-21T17:28:18Z\n" +
		"Claude and GPT models\tWeekly Limit Remaining\t100%\t1970-01-01T00:00:00Z\n" +
		"Claude and GPT models\tFive Hour Limit Remaining\t90%\t2026-11-28T19:01:47Z\n"
	q, err := AgyQuotas(output)
	if err != nil || len(q.Windows) != 4 {
		t.Fatalf("%+v %v", q, err)
	}
	if f := q.Windows[0]; f.Scope != "gemini" || f.Window != "week" || f.Utilization != 4 || f.ResetAt != "2026-11-28T12:28:18Z" {
		t.Fatalf("gemini week: %+v", f)
	}
	if f := q.Windows[1]; f.Scope != "gemini" || f.Window != "5h" || f.Utilization != 28.5 {
		t.Fatalf("gemini 5h: %+v", f)
	}
	if f := q.Windows[2]; f.Scope != "claude-gpt" || f.Window != "week" || f.Utilization != 0 || f.ResetAt != "" {
		t.Fatalf("claude-gpt week (epoch host must clear ResetAt): %+v", f)
	}
	if f := q.Windows[3]; f.Scope != "claude-gpt" || f.Window != "5h" || f.Utilization != 10 || f.ResetAt != "2026-11-28T19:01:47Z" {
		t.Fatalf("claude-gpt 5h: %+v", f)
	}
	if _, err := AgyQuotas("Fetching…\n"); err == nil {
		t.Fatal("empty output accepted")
	}
}
