package claude

// The stop-then-wake-up race: an end arriving during a wake-up's `claude rm` and restart must not bring the conversation back.
// The end was only checked at the start of piloter, and Finish only marked it when `claude stop` returned.

import (
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func TestRaceEndDuringJobRemoval(t *testing.T) {
	b, cli, transcript := bgBench(t)
	stoppedJob(t, b, cli, transcript, 0)
	rm := cli.response
	end := ""
	cli.response = func(cmd []string) (int, string) {
		c := withoutScope(cmd)
		if len(c) == 3 && c[1] == "rm" && end == "" {
			r, err := b.c.Terminate(contract.TerminateTarget{Job: bgJob, Binary: "/x/claude"})
			if err != nil {
				t.Errorf("Terminer : %v", err)
			}
			end = r
		}
		return rm(cmd)
	}
	l := b.delivery(bgKey, filepath.Join(t.TempDir(), "morte.sock"))
	if err := l.Deliver("un message pour la session", &contract.DeliveryMessage{ID: "60"}); err != nil {
		t.Fatal(err)
	}
	b.c.drive(l)
	lines := strings.Join(cli.lines(), "\n")
	if end != "claude stop "+bgJob {
		t.Fatalf("la fin n'a pas eu lieu pendant le réveil : %q (%s)", end, lines)
	}
	if strings.Contains(lines, "--bg") {
		t.Errorf("conversation terminée réveillée :\n%s", lines)
	}
	if n, e := account(b.c.pendingFolder(bgKey)), account(b.c.inProgressFolder(bgKey)); n != 0 || e != 0 {
		t.Errorf("messages d'une conversation terminée gardés : %d en attente, %d en cours", n, e)
	}
	if !journalContains(b, "ended by Odea during wake-up (before claude --bg --resume)") {
		t.Errorf("journal : %q", b.journaled)
	}
	b.c.lmu.Lock()
	r := b.c.byKey(bgKey)
	failures, fallbackValue := r.bgFailures, r.printFallback
	b.c.lmu.Unlock()
	if failures != 0 || fallbackValue {
		t.Errorf("fin comptée comme raté : %d échecs, repli -p %v", failures, fallbackValue)
	}
	b.c.drive(l)
	if strings.Contains(strings.Join(cli.lines(), "\n"), "--bg") || b.turnCount() != 0 {
		t.Errorf("réveil après la fin : %q, %d tours", cli.lines(), b.turnCount())
	}
}

func TestRaceEndDuringLaunch(t *testing.T) {
	b, cli, _ := bgBench(t)
	bg := cli.response
	end := ""
	cli.response = func(cmd []string) (int, string) {
		c := withoutScope(cmd)
		if len(c) > 2 && c[1] == "--bg" && end == "" {
			r, err := b.c.Terminate(contract.TerminateTarget{Job: bgJob, Binary: "/x/claude"})
			if err != nil {
				t.Errorf("Terminer : %v", err)
			}
			end = r
		}
		return bg(cmd)
	}
	l := b.delivery(bgKey, filepath.Join(t.TempDir(), "morte.sock"))
	if err := l.Deliver("un message pour la session", &contract.DeliveryMessage{ID: "61"}); err != nil {
		t.Fatal(err)
	}
	b.c.drive(l)
	lines := cli.lines()
	if end == "" || len(lines) != 3 {
		t.Fatalf("appels : %q", lines)
	}
	if withoutScope(cli.calls[0].cmd)[1] != "--bg" || lines[1] != "/x/claude stop "+bgJob || lines[2] != "/x/claude stop "+bgJob {
		t.Errorf("appels : %q", lines)
	}
	if !journalContains(b, "job "+bgJob+" woken after termination: stopped") ||
		!journalContains(b, "during claude --bg --resume") || journalContains(b, "woken in background") {
		t.Errorf("journal : %q", b.journaled)
	}
	if n, e := account(b.c.pendingFolder(bgKey)), account(b.c.inProgressFolder(bgKey)); n != 0 || e != 0 {
		t.Errorf("messages : %d en attente, %d en cours", n, e)
	}
}

// Finish marks the end before `claude stop`: a wake-up that re-reads the table during the stop sees it.
// A successful stop keeps the mark.
func TestTerminateMarksBeforeStop(t *testing.T) {
	b, cli, _ := bgBench(t)
	during := false
	cli.response = func(cmd []string) (int, string) {
		if withoutScope(cmd)[1] == "stop" {
			during = b.c.isFinished(b.c.launchedByKey(bgKey))
		}
		return 0, ""
	}
	if _, err := b.c.Terminate(contract.TerminateTarget{Job: bgJob, Binary: "/x/claude"}); err != nil {
		t.Fatal(err)
	}
	if !during {
		t.Error("pendant `claude stop`, la conversation n'est pas encore marquée terminée")
	}
	if !b.c.isFinished(b.c.launchedByKey(bgKey)) {
		t.Error("après l'arrêt : pas terminée")
	}
	if n := countJournal(b, "ended: no more wake-ups"); n != 1 {
		t.Errorf("journal « plus de réveil » : %d fois", n)
	}
	if _, err := b.c.Terminate(contract.TerminateTarget{Job: bgJob, Binary: "/x/claude"}); err != nil {
		t.Fatal(err)
	}
	if n := countJournal(b, "ended: no more wake-ups"); n != 1 {
		t.Errorf("journal « plus de réveil » après une seconde fin : %d fois", n)
	}
}
