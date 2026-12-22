package delivery

// The served welcome, bounded to the tool's cap (short welcome sheet, then a
// line), the fallback in the log, and its push to Odea, which the hook shim
// does not wait for.

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

// fakeCapTool: a tool with a welcome cap (Claude Code: 10,000).
type fakeCapTool struct {
	*fakeTool
	car, oct int
}

func (o *fakeCapTool) WelcomeCap() (int, int) { return o.car, o.oct }

// servedWelcome: a welcome for which Odea returns a full sheet of `complete`
// characters and a short one of `courte`; `put` receives each push (nil: no
// push).
func servedWelcome(t *testing.T, complete, short int, put func(path string, body any)) (*Welcome, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var journal []string
	a := NewWelcome(v3TimedCall(t, func(m, ch string, body any, _ time.Duration, _ int64) (any, error) {
		switch {
		case m == "POST" && ch == "/api/v3/sessions":
			return map[string]any{
				"session_id": 61,
				"code":       "dalor",
				"identity": map[string]any{
					"machine":    "host",
					"repo":       "agora",
					"agent_type": "claude-code",
					"handle":     "agora-claude",
					"name":       "agora-claude",
				},
				"wake_mode": "push",
			}, nil
		case m == "GET" && strings.Contains(ch, "short=true"):
			return map[string]any{"text": "COURTE" + strings.Repeat("c", short-6) + "\n"}, nil
		case m == "GET":
			return map[string]any{"text": "COMPLETE" + strings.Repeat("x", complete-8) + "\n"}, nil
		case m == "PUT" && put != nil:
			put(ch, body)
			return map[string]any{}, nil
		}
		t.Errorf("appel inattendu %s %s", m, ch)
		return nil, nil
	}), fakeMachine{parents: map[int]int{999: 4242}}, nil)
	a.Tools = []contract.Tool{&fakeCapTool{fakeTool: &fakeTool{name: "claude-code", label: "Claude Code"}, car: 10000}}
	a.Root = func(string) string { return "/home/alice/projects/perso/agora" }
	a.Journal = func(l string) { mu.Lock(); journal = append(journal, l); mu.Unlock() }
	return a, &journal
}

func TestTooLongSheetShortOneServed(t *testing.T) {
	a, j := servedWelcome(t, 12000, 3000, nil)
	var rep testStartReply
	decodeTestJSON(t, a.Start(startSignal(), 999, true), &rep)
	output := rep.Output
	if !strings.Contains(output, "COURTE") || strings.Contains(output, "COMPLETE") {
		t.Fatalf("la courte doit être servie : %.120q", output)
	}
	// the identity is that of the welcome sheet (here, dummy); the connector
	// no longer prefixes its own. The wake-up remains.
	if strings.HasPrefix(output, "Odea — host › agora") || !strings.Contains(output, "\nWake-up: ") {
		t.Errorf("fiche puis réveil : %.200q", output)
	}
	// The log gives the size of the full welcome, the one that exceeded.
	complete := strings.Replace(output, "COURTE"+strings.Repeat("c", 3000-6), "COMPLETE"+strings.Repeat("x", 12000-8), 1)
	car, _ := contract.MeasureWelcome(complete)
	expected := fmt.Sprintf("full sheet %d chars > cap 10000 from Claude Code: short sheet served (session 61)", car)
	if len(*j) != 1 || (*j)[0] != expected {
		t.Errorf("journal : %v\nattendu : %s", *j, expected)
	}
}

func TestEvenShortOneExceedsOneLine(t *testing.T) {
	a, j := servedWelcome(t, 12000, 11000, nil)
	var rep testStartReply
	decodeTestJSON(t, a.Start(startSignal(), 999, true), &rep)
	output := rep.Output
	if strings.Contains(output, "COURTE") || strings.Contains(output, "COMPLETE") {
		t.Fatalf("ni l'une ni l'autre : %.120q", output)
	}
	// the connector's identity line precedes the line put in place of the
	// welcome sheet (the server's one left with it).
	if !strings.HasPrefix(output, "Odea — host › agora › Claude Code · session \"dalor\" (#61") ||
		!strings.Contains(output, "\nOdea — welcome sheet too long for Claude Code (") ||
		!strings.Contains(output, " chars): run `odea welcome` to read it\n") {
		t.Errorf("la ligne : %q", output)
	}
	if len(*j) != 2 || !strings.HasPrefix((*j)[1], "short sheet ") || !strings.Contains((*j)[1], "one-line fallback served") {
		t.Errorf("journal : %v", *j)
	}
}

func TestUnderCapNothingMoves(t *testing.T) {
	a, j := servedWelcome(t, 5000, 3000, nil)
	var rep testStartReply
	decodeTestJSON(t, a.Start(startSignal(), 999, true), &rep)
	output := rep.Output
	if !strings.Contains(output, "COMPLETE") || len(*j) != 0 {
		t.Errorf("sortie %.80q, journal %v", output, *j)
	}
}

type pushedWelcomeBody struct {
	Texte             string `json:"body"`
	Courte            bool   `json:"short"`
	Caracteres        int    `json:"characters"`
	Octets            int    `json:"bytes"`
	PlafondCaracteres int    `json:"max_characters"`
	Outil             string `json:"tool"`
	Source            string `json:"source"`
}

func TestUnexpectedPush(t *testing.T) {
	released := make(chan struct{})
	received := make(chan pushedWelcomeBody, 1)
	var path string
	a, _ := servedWelcome(t, 12000, 3000, func(ch string, body any) {
		<-released // slow Odea: the hook shim must not wait for it
		path = ch
		var decoded pushedWelcomeBody
		decodeTestJSON(t, body, &decoded)
		received <- decoded
	})
	a.PushServed = true
	done := make(chan testStartReply, 1)
	go func() {
		var rep testStartReply
		decodeTestJSON(t, a.Start(startSignal(), 999, true), &rep)
		done <- rep
	}()
	var r testStartReply
	select {
	case r = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Demarrer attend la poussée de l'accueil servi")
	}
	close(released)
	var c pushedWelcomeBody
	select {
	case c = <-received:
	case <-time.After(3 * time.Second):
		t.Fatal("l'accueil servi n'a pas été poussé")
	}
	if path != "/api/v3/connector/sessions/61/welcome" {
		t.Errorf("chemin %q", path)
	}
	car, oct := contract.MeasureWelcome(r.Output)
	if c.Texte != r.Output || !c.Courte || c.Caracteres != car || c.Octets != oct ||
		c.PlafondCaracteres != 10000 || c.Outil != "claude-code" || c.Source != "startup" {
		t.Errorf("corps poussé : %+v", c)
	}
}

func TestMeasureWelcome(t *testing.T) {
	// "é": 1 UTF-16 unit, 2 bytes; "😀": 2 units, 4 bytes; the line break is
	// escaped in JSON (2 bytes), quotes surround it.
	car, oct := contract.MeasureWelcome("é😀\n")
	if car != 4 || oct != 2+4+2+2 {
		t.Errorf("car %d, oct %d", car, oct)
	}
}
