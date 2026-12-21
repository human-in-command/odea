package delivery

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

func TestWatchesWaitRawLongCommand(t *testing.T) {
	listening := make(chan struct{}, 1)
	stopped := make(chan struct{}, 1)
	d := NewDeliverer(func(string, string, any, time.Duration, int64) (any, error) {
		return nil, nil
	}, []contract.Tool{&fakeTool{name: "zcode"}}, fakeMachine{})
	d.Journal = func(msg string) {
		if strings.Contains(msg, "listening") {
			select {
			case listening <- struct{}{}:
			default:
			}
		}
		if strings.Contains(msg, "stopped") {
			select {
			case stopped <- struct{}{}:
			default:
			}
		}
	}
	d.put(&Served{SessionID: 42, Tool: "zcode", Key: "sess_abc"})

	w := &Watches{}
	waitFn := w.Wait(d, 2)

	badOut := string(waitFn([]byte(`{"signal":{}}`), 0, false, nil))
	wantUsage := `{"v":2,"code":2,"output":"usage: watch without a session (--session sess_…)","notes":[]}`
	if badOut != wantUsage {
		t.Fatalf("missing key reply = %s, want %s", badOut, wantUsage)
	}

	unservedOut := string(waitFn([]byte(`{"signal":{"key":"sess_other","tool":"zcode"}}`), 0, false, nil))
	if !strings.Contains(unservedOut, `"code":1`) || !strings.Contains(unservedOut, "not_served") {
		t.Fatalf("unserved reply = %s", unservedOut)
	}

	client, server := net.Pipe()
	done := make(chan []byte, 1)
	go func() {
		done <- waitFn([]byte(`{"signal":{"key":"sess_abc","tool":"zcode"}}`), 0, false, server)
	}()

	select {
	case <-listening:
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not start listening")
	}
	if !w.Up("zcode", "sess_abc") {
		t.Fatal("expected watch to be up while connection is open")
	}

	_ = client.Close()
	_ = server.Close()
	select {
	case rep := <-done:
		if rep != nil {
			t.Fatalf("expected nil reply when watch exits, got %s", string(rep))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not exit after connection close")
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not log stop")
	}
	if w.Up("zcode", "sess_abc") {
		t.Fatal("expected watch to be down after connection close")
	}
}

func TestUnsubscriptionOffWithSessionEntries(t *testing.T) {
	var deletedPaths []string
	unsub := &Unsubscription{
		Call: func(method, path string, _ any, _ time.Duration, _ int64) (any, error) {
			deletedPaths = append(deletedPaths, method+" "+path)
			return nil, nil
		},
		Sessions: func() ([]local.SessionEntry, error) {
			return []local.SessionEntry{
				{SessionID: 11, SessionKey: "k-11", HasKey: true},
				{SessionID: 22, SessionKey: "k-22", HasKey: true},
			}, nil
		},
		Identifier: func(int, bool, map[string]string, string) (*local.Identification, error) {
			return &local.Identification{SessionID: 22}, nil
		},
	}

	rep, err := unsub.Off(map[string]any{"session_id": int64(11)}, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if pyjson.Str(rep.Get("session_key")) != "k-11" {
		t.Fatalf("session_id lookup key = %q, want k-11", pyjson.Str(rep.Get("session_key")))
	}

	rep, err = unsub.Off(map[string]any{"session_key": "k-22"}, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pyjson.Str(rep.Get("detachment")), "session 22 detached") {
		t.Fatalf("session_key detachment = %q", pyjson.Str(rep.Get("detachment")))
	}

	rep, err = unsub.Off(map[string]any{}, 100, true)
	if err != nil {
		t.Fatal(err)
	}
	if pyjson.Str(rep.Get("session_key")) != "k-22" {
		t.Fatalf("ancestry lookup key = %q, want k-22", pyjson.Str(rep.Get("session_key")))
	}

	want := `["DELETE /api/v3/sessions/11","DELETE /api/v3/sessions/22","DELETE /api/v3/sessions/22"]`
	got, _ := json.Marshal(deletedPaths)
	if string(got) != want {
		t.Fatalf("deleted paths = %s, want %s", string(got), want)
	}
}
