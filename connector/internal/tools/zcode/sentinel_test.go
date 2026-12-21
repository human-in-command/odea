package zcode

// Test of the protocol client: the engine is a FAKE — a bit of code that speaks the
// same NDJSON over pipes, makes the server callbacks and records our answers. The
// real engine is played on the test bench (throwaway sessions), not here.

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type fake struct {
	receivedOnes map[string]rpcEnvelope // our answers to the callbacks, by id
	receivedMu   chan struct{}
	write        func(any)
	keyCalls     *int
}

// brancher: a Client over pipes, without exec — the core alone.
func plugClient(t *testing.T, headers Headers) (*Client, *fake) {
	t.Helper()
	rMoteur, wClient, err := os.Pipe() // the client writes, the fake reads
	if err != nil {
		t.Fatal(err)
	}
	rClient, wMoteur, err := os.Pipe() // the fake writes, the client reads
	if err != nil {
		t.Fatal(err)
	}
	if headers == nil {
		headers = func() (string, error) { return "cle-factice", nil }
	}
	c := &Client{cfg: SentinelConfig{
		Binary: "faux", Folder: "/tmp", Builtin: "b", Personal: "p",
		Headers: headers, Journal: func(string) {},
		CallTimeout: 2 * time.Second,
	}, calls: map[string]chan rpcEnvelope{},
		evReveil: make(chan struct{}, 1), done: make(chan struct{})}
	c.stdin = wClient
	f := &fake{receivedOnes: map[string]rpcEnvelope{}, receivedMu: make(chan struct{}, 1)}
	f.write = func(obj any) {
		b, _ := json.Marshal(obj)
		wMoteur.Write(append(b, '\n'))
	}
	go func() {
		defer rMoteur.Close()
		defer wMoteur.Close()
		r := bufio.NewReader(rMoteur)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			var d rpcEnvelope
			if json.Unmarshal([]byte(line), &d) != nil {
				continue
			}
			if d.ID != "" && d.Method != "" {
				// a request FROM the client: the fake answers an empty list.
				f.write(rpcResultMsg{ID: d.ID, Result: struct {
					Sessions []any `json:"sessions"`
				}{Sessions: []any{}}})
				continue
			}
			if d.ID != "" {
				f.receivedMu <- struct{}{}
				f.receivedOnes[d.ID] = d
				<-f.receivedMu
			}
		}
	}()
	go c.read(bufio.NewReader(rClient))
	return c, f
}

func TestClientCallRoundTrip(t *testing.T) {
	c, _ := plugClient(t, nil)
	resp, err := c.Call(context.Background(), "session/list", nil)
	if err != nil {
		t.Fatalf("session/list : %v", err)
	}
	if resp == nil {
		t.Fatal("réponse vide")
	}
}

// REAL line from the test bench (flat form: type and payload in params).
const realLine = `{"method":"session/event","params":{"deliveryKind":"desktop-continuous","eventId":"f9d22f5e","payload":{"response":"PREMIER","tokenCount":19120},"seq":19,"sessionId":"sess_x","timestamp":1791220104050,"traceId":"741c","turnId":"turn_7b","type":"turn.completed"}}`

func TestNotificationRealShape(t *testing.T) {
	c, _ := plugClient(t, nil)
	c.handle([]byte(realLine))
	ev := waitEvent(t, c)
	if ev.Type != "turn.completed" || ev.SessionID != "sess_x" {
		t.Fatalf("forme réelle mal lue : %+v", ev)
	}
	var payload struct {
		Response string `json:"response"`
	}
	if json.Unmarshal(ev.Payload, &payload) != nil || payload.Response != "PREMIER" {
		t.Fatalf("payload à plat mal lu : %s", ev.Payload)
	}
}

func TestNotificationNestedShapeFallback(t *testing.T) {
	// A future variant that would go back to the nested form must not break the driver:
	// the fallback reads it.
	c, _ := plugClient(t, nil)
	c.handle([]byte(`{"method":"session/event","params":{"sessionId":"sess_y",
		"event":{"type":"turn.failed","payload":{"error":"x"}}}}`))
	ev := waitEvent(t, c)
	if ev.Type != "turn.failed" || ev.SessionID != "sess_y" {
		t.Fatalf("repli mal lu : %+v", ev)
	}
}

func waitEvent(t *testing.T, c *Client) Event {
	t.Helper()
	output := c.Events()
	select {
	case ev := <-output:
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("pas d'événement")
		return Event{}
	}
}

func TestClientCallToleratesNonIntErrorCodeAndStringError(t *testing.T) {
	c, _ := plugClient(t, nil)
	c.handle([]byte(`{"id":"req1","error":{"code":"NON_INT","message":"bad"}}`))
	// Inject a pending call directly to verify resolve delivers non-standard errors immediately.
	ch := make(chan rpcEnvelope, 1)
	c.mu.Lock()
	c.calls["req2"] = ch
	c.calls["req3"] = make(chan rpcEnvelope, 1)
	c.mu.Unlock()
	c.handle([]byte(`{"id":"req2","error":{"code":"NON_INT","message":"bad"}}`))
	c.handle([]byte(`{"id":"req3","error":"string-error"}`))

	select {
	case resp := <-ch:
		if len(resp.Error) == 0 {
			t.Fatalf("expected error payload, got %+v", resp)
		}
	case <-time.After(time.Second):
		t.Fatal("req2 dropped instead of reaching resolve")
	}

	// Also verify Call returns immediately when error is non-object or has string code.
	rMoteur, wClient, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rClient, wMoteur, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c2 := &Client{cfg: SentinelConfig{CallTimeout: 2 * time.Second}, calls: map[string]chan rpcEnvelope{},
		evReveil: make(chan struct{}, 1), done: make(chan struct{})}
	c2.stdin = wClient
	go func() {
		defer rMoteur.Close()
		defer wMoteur.Close()
		r := bufio.NewReader(rMoteur)
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		var req rpcEnvelope
		if json.Unmarshal([]byte(line), &req) == nil && req.ID != "" {
			_, _ = wMoteur.Write([]byte(`{"id":"` + req.ID + `","error":{"code":"E_STR","message":"custom error"}}` + "\n"))
		}
	}()
	go c2.read(bufio.NewReader(rClient))

	_, err = c2.Call(context.Background(), "session/list", nil)
	if err == nil || !strings.Contains(err.Error(), "custom error") {
		t.Fatalf("expected immediate custom error, got %v", err)
	}
}
