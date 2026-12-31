package opencode

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type liveMachine struct{ fakeMachine }

func (liveMachine) ProcessAlive(int, string) (bool, error) { return true, nil }
func (liveMachine) ProcessStart(int) (string, error)       { return "s", nil }

func TestWatchAttachFollowsTheTurnUntilItsSessionAttaches(t *testing.T) {
	t.Parallel()
	a := newTestAgent()
	a.Machine = liveMachine{}
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	conv := &conversation{}
	conv.SetSpinePersisted(&persistedTurn{PID: 7, Start: "s", Errors: errs, Output: filepath.Join(dir, "t.out")})
	conv.Conversation = "ses_x"
	a.Convs["k"] = conv
	serverPath, passwordPath := turnFiles(errs)

	if p, _, _ := a.livePort("k"); p != nil {
		t.Fatal("no server yet: no port")
	}
	steps, attachedAt := 0, 0
	a.Sleep = func(time.Duration) {
		steps++
		switch steps {
		case 2:
			must(t, os.WriteFile(serverPath, []byte(`{"url":"http://127.0.0.1:5000"}`), 0o600))
			must(t, os.WriteFile(passwordPath, []byte("pw"), 0o600))
		case 3:
			if p, _, _ := a.livePort("k"); p != nil {
				attachedAt = steps
			}
			must(t, os.WriteFile(turnClosedPath(serverPath), []byte("closed"), 0o600))
		}
	}
	a.watchAttach("k")
	a.watchAttach("k")
	a.Jobs.Wait()
	if attachedAt != 3 || steps != 3 {
		t.Fatalf("the watch should look again until the attach, then end with the turn: steps=%d attachedAt=%d", steps, attachedAt)
	}
	if len(a.attaching) != 0 {
		t.Fatal("the watch is forgotten when it ends")
	}
}

func TestWatchAttachWithoutATurnWatchesNothing(t *testing.T) {
	t.Parallel()
	a := newTestAgent()
	a.Machine = liveMachine{}
	a.Convs["k"] = &conversation{}
	a.watchAttach("k")
	a.Jobs.Wait()
	if len(a.attaching) != 0 {
		t.Fatal("nothing to watch")
	}
}

func TestHasUserMessage(t *testing.T) {
	t.Parallel()
	if hasUserMessage(nil) || hasUserMessage([]sessionMessage{{Role: "assistant"}}) {
		t.Fatal("no user message: the launch prompt has not landed")
	}
	if !hasUserMessage([]sessionMessage{{Role: "user"}}) {
		t.Fatal("a user message: the launch prompt has landed")
	}
}

func TestLaunchPromptLanded(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		status int
		body   string
		fail   bool
		want   bool
	}{
		{name: "user message", status: 200, body: `[{"info":{"id":"m1","role":"user"},"parts":[]}]`, want: true},
		{name: "assistant only", status: 200, body: `[{"info":{"id":"m1","role":"assistant"},"parts":[]}]`},
		{name: "empty", status: 200, body: `[]`},
		{name: "5xx", status: 503, body: `[{"info":{"id":"m1","role":"user"}}]`},
		{name: "cut", fail: true},
	}
	for _, c := range cases {
		p := &serverPort{url: "http://127.0.0.1:5000", sid: "ses_x", hc: &http.Client{Transport: fakeTransport(
			func(*http.Request) (*http.Response, error) {
				if c.fail {
					return nil, io.ErrUnexpectedEOF
				}
				return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(c.body))}, nil
			})}}
		if got := launchPromptLanded(p); got != c.want {
			t.Fatalf("%s: got %v", c.name, got)
		}
	}
}

// recorded: only a 200 and a 404 are definite answers; anything else is unknown.
func TestRecordedKnownOnlyForADefiniteAnswer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status      int
		fail        bool
		have, known bool
	}{
		{status: 200, have: true, known: true},
		{status: 404, known: true},
		{status: 500},
		{status: 503},
		{status: 401},
		{fail: true},
	}
	for _, c := range cases {
		p := &serverPort{url: "http://127.0.0.1:5000", sid: "ses_x", hc: &http.Client{Transport: fakeTransport(
			func(*http.Request) (*http.Response, error) {
				if c.fail {
					return nil, io.ErrUnexpectedEOF
				}
				return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}}
		if have, known := p.recorded("m"); have != c.have || known != c.known {
			t.Fatalf("%+v: have=%v known=%v", c, have, known)
		}
	}
}

func TestUnconfirmedHandGoesBackAtTheEndOfTheTurn(t *testing.T) {
	t.Parallel()
	a := newTestAgent()
	a.Convs["k"] = &conversation{}
	q := turnspine.NewQueue[*conversation](a, "k")
	landed := afterLanded(q)
	a.Queues.Keep("k", q)
	a.PrepareTurn = func(string, []turnspine.Entry) (turnspine.TurnPrep[*conversation], int, bool) {
		return turnspine.TurnPrep[*conversation]{}, turnspine.TurnWaiting, false
	}
	_ = q.Deliver("hello", &contract.DeliveryMessage{ID: "5"})
	awaitLanded(t, landed)
	_, hand := q.TakeInTurn(time.Hour)
	if hand == "" {
		t.Fatal("the message is not handed: the launch had not given it back to the queue")
	}
	if q.Pending() != 0 {
		t.Fatalf("the message is handed: hand=%q pending=%d", hand, q.Pending())
	}
	a.finishSteers("k", "tk", turnspine.Hands{Steered: map[string][]string{hand: {"5"}}}, `{"type":"odea_entered_done"}`)
	if q.Pending() != 1 {
		t.Fatalf("the record does not show it: it is back in the queue, pending=%d", q.Pending())
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func afterLanded(q *turnspine.Queue[*conversation]) <-chan struct{} {
	landed := make(chan struct{}, 1)
	q.SetAfterFunc(func(time.Duration, func()) *time.Timer {
		select {
		case landed <- struct{}{}:
		default:
		}
		return nil
	})
	return landed
}

func awaitLanded(t *testing.T, landed <-chan struct{}) {
	t.Helper()
	select {
	case <-landed:
	case <-time.After(10 * time.Second):
		t.Fatal("the launch never gave the message back to the queue")
	}
}

func TestHandSeenOnlyInTheFinalRecordIsEntered(t *testing.T) {
	t.Parallel()
	a := newTestAgent()
	a.Convs["k"] = &conversation{}
	q := turnspine.NewQueue[*conversation](a, "k")
	landed := afterLanded(q)
	a.Queues.Keep("k", q)
	a.PrepareTurn = func(string, []turnspine.Entry) (turnspine.TurnPrep[*conversation], int, bool) {
		return turnspine.TurnPrep[*conversation]{}, turnspine.TurnWaiting, false
	}
	_ = q.Deliver("hello", &contract.DeliveryMessage{ID: "5"})
	awaitLanded(t, landed)
	_, hand := q.TakeInTurn(time.Hour)
	if hand == "" {
		t.Fatal("the message is not handed: the launch had not given it back to the queue")
	}
	msgs := []sessionMessage{{ID: messageIDFor(hand), Role: "user", Text: turnspine.HandMarker(hand, []string{"5"}) + "\n\nhello"}, {ID: "msg_z", Role: "assistant", ParentID: messageIDFor(hand), Done: true}}
	out := strings.Join(enteredLines("ses_x", msgs), "\n") + "\n" + `{"type":"odea_entered_done"}`
	a.finishSteers("k", "tk", turnspine.Hands{Steered: map[string][]string{hand: {"5"}}}, out)
	if q.Pending() != 0 {
		t.Fatalf("an entered message is not given back to the queue, pending=%d", q.Pending())
	}
}
