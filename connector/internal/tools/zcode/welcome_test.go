package zcode

import (
	"encoding/json"
	"fmt"
	"odea/connector/internal/testhome"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
	"os"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func (m *simulatedMachine) CommandLine(int) ([]string, error) { return []string{"zcode-cli"}, nil }

type trialLock struct{}

func (trialLock) Release() error { return nil }

func (m *simulatedMachine) Lock(string) (contract.Lock, error) { return trialLock{}, nil }

type trialWelcomeContext struct {
	root      string
	deliverer contract.DelivererWelcome
	paths     *[]string
	declared  *[]contract.Signal
	tool      contract.Tool
}

func (a trialWelcomeContext) RootOf(string) string { return a.root }
func (a trialWelcomeContext) Declare(sig contract.Signal, repo string) (json.RawMessage, error) {
	if a.declared != nil {
		*a.declared = append(*a.declared, sig)
	}
	return rawAnswer(apiv3.DeclareSessionResponse{
		SessionID: 80,
		Code:      "abc",
		Identity: apiv3.DeclareSessionIdentity{
			Name:   "d-zcode",
			Handle: "d-zcode@m",
		},
	})
}
func (a trialWelcomeContext) Do(method, path string, body any, _ time.Duration, _ int64) (json.RawMessage, error) {
	v3fake.Route(nil, method, path)
	if a.paths != nil {
		*a.paths = append(*a.paths, path)
	}
	if strings.Contains(path, "/welcome") {
		return rawAnswer(apiv3.SessionWelcomeResponse{Text: "fiche"})
	}
	return rawAnswer(struct{}{})
}
func (trialWelcomeContext) IdentityLine(ident contract.WelcomeIdentity, sid int64, code, role string) string {
	return fmt.Sprintf("identité %s (session %d)", ident.Name, sid)
}

// Copy of delivery.WelcomeSheetPath: this package does not import delivery.
func (trialWelcomeContext) WelcomeSheetPath(sid int64, source string) string {
	return fmt.Sprintf("/api/v3/sessions/%d/welcome?format=json&access=command", sid)
}
func (trialWelcomeContext) Record(string) {}
func (trialWelcomeContext) ValidateSignal(sig contract.Signal) (contract.Signal, error) {
	return sig, nil
}

func (trialWelcomeContext) BoundWelcome(_, _ string, _ int64, _ string, before []string, sheet string, after []string) (string, bool) {
	return strings.Join(append(append(append([]string{}, before...), sheet), after...), "\n"), false
}
func (trialWelcomeContext) AgoraAddress() string                     { return "https://odea.test" }
func (trialWelcomeContext) BinaryPath() string                       { return "/x/agora" }
func (a trialWelcomeContext) DelivererOf() contract.DelivererWelcome { return a.deliverer }

func (a trialWelcomeContext) WakeupLines(sig contract.Signal, _ int64, wasDelivered bool, reason string) []string {
	if wasDelivered {
		return []string{contract.DeliveredWakeupLine(contract.IdleWakeup(a.tool, sig.Key))}
	}
	return []string{contract.NoWakeupLine(reason)}
}

type trialDelivererWelcome struct {
	calls []contract.Signal
}

func (l *trialDelivererWelcome) ServeSignal(sig contract.Signal, _ int, _ bool, _ bool) (string, error) {
	l.calls = append(l.calls, sig)
	return "livrée par le connecteur de la machine", nil
}

func TestWatchLine(t *testing.T) {
	testhome.Set(t, t.TempDir())
	txt := watchLine("/x/odea", "sess_bureau", 80, true)
	if !strings.Contains(txt, "odea attendre --session sess_bureau --odea-session 80") {
		t.Fatalf("commande absente : %s", txt)
	}
	if b, err := os.ReadFile(ZCodeWatchFile("sess_bureau")); err != nil || !strings.Contains(string(b), "odea attendre") {
		t.Fatalf("fichier de veille : %v %q", err, b)
	}
	if d := watchLine("/x/odea", "sess_degrade", 80, false); !strings.Contains(d, "DEGRADED") {
		t.Fatalf("sans boîte : %s", d)
	}
}

func zcodeDesktop(t *testing.T) *ZCode {
	t.Helper()
	testhome.Set(t, t.TempDir())
	return &ZCode{machine: &simulatedMachine{}, launchedList: map[string]*launchedConversation{}, Journal: func(string) {}, gitRoot: fakeRepo}
}

func TestZCodeWelcomeSheetCommand(t *testing.T) {
	z := zcodeDesktop(t)
	var paths []string
	deliverer := &trialDelivererWelcome{}
	a := trialWelcomeContext{root: "/d/depot", deliverer: deliverer, paths: &paths}
	sig := contract.Signal{Tool: "zcode", Key: "sess_bureau", PID: 4242, WithPID: true, Cwd: "/d/depot",
		Source: "startup", Inbox: true, WithInbox: true}
	r := z.StartWelcome(a, sig, 999, true, false)
	sheet := ""
	for _, c := range paths {
		if strings.Contains(c, "/welcome") {
			sheet = c
		}
	}
	if sheet != a.WelcomeSheetPath(80, "startup") || !strings.Contains(sheet, "access=command") {
		t.Errorf("fiche demandée : %q (chemins : %v)", sheet, paths)
	}
	for _, missing := range []string{"curl", "X-Odea-Token", "Rappel de conduite"} {
		if strings.Contains(r.Output, missing) {
			t.Errorf("%q dans la sortie : %s", missing, r.Output)
		}
	}
	if !strings.Contains(r.Output, "fiche") || !strings.Contains(r.Output, "Idle watch") {
		t.Errorf("fiche ou veille absente : %s", r.Output)
	}
	if len(deliverer.calls) != 1 || deliverer.calls[0].Access != "commande" {
		t.Fatalf("signal confié au livreur : %+v", deliverer.calls)
	}
}

func TestZCodeWelcomeAction(t *testing.T) {
	z := zcodeDesktop(t)
	z.launchedList["zcode-1-1"] = &launchedConversation{Job: "zcode-1-1", Key: "sess_lancee", Role: "Accueil lot 2", Action: 1050}
	var declared []contract.Signal
	a := trialWelcomeContext{root: "/d/depot", deliverer: &trialDelivererWelcome{}, declared: &declared}
	z.StartWelcome(a, contract.Signal{Tool: "zcode", Key: "sess_lancee", PID: 4242, WithPID: true, Cwd: "/d/depot",
		Source: "startup"}, 999, true, false)
	z.StartWelcome(a, contract.Signal{Tool: "zcode", Key: "sess_bureau", PID: 4242, WithPID: true, Cwd: "/d/depot",
		Source: "startup"}, 999, true, false)
	if len(declared) != 2 || declared[0].Action != 1050 || declared[0].Role != "Accueil lot 2" || declared[1].Action != 0 {
		t.Fatalf("%+v", declared)
	}
}

func TestZCodeWelcomeSingleIdentity(t *testing.T) {
	z := zcodeDesktop(t)
	a := trialWelcomeContext{root: "/d/depot", deliverer: &trialDelivererWelcome{}}
	sig := contract.Signal{Tool: "zcode", Key: "sess_bureau", PID: 4242, WithPID: true, Cwd: "/d/depot",
		Source: "startup", Inbox: true, WithInbox: true}
	if r := z.StartWelcome(a, sig, 999, true, false); strings.Contains(r.Output, "identité d-zcode") ||
		!strings.HasPrefix(r.Output, "fiche") {
		t.Errorf("démarrage : %s", r.Output)
	}
	sig.Source = "compact"
	if r := z.StartWelcome(a, sig, 999, true, false); !strings.HasPrefix(r.Output, "identité d-zcode (session 80)\nResumed (compact)") {
		t.Errorf("reprise : %s", r.Output)
	}
}

func rawAnswer(answer any) (json.RawMessage, error) {
	if answer == nil {
		return nil, nil
	}
	return json.Marshal(answer)
}
