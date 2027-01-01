package opencode

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerIsReadOncePerNewStep(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "t.out")
	write := func(s string) {
		f, err := os.OpenFile(out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(s)
		_ = f.Close()
	}
	reads := 0
	fetch := func() ([]sessionMessage, error) { reads++; return nil, nil }
	r := &stepRead{}
	write(`{"type":"step_start","sessionID":"ses_x"}` + "\n")
	r.read(out, fetch)
	r.read(out, fetch)
	write(`{"type":"tool_use","part":{"state":{"output":"..."}}}` + "\n")
	r.read(out, fetch)
	if reads != 1 {
		t.Fatalf("one reading for one step, got %d", reads)
	}
	write(`{"type":"step_finish"}` + "\n" + `{"type":"step_start"}` + "\n")
	r.read(out, fetch)
	r.read(out, fetch)
	if reads != 2 {
		t.Fatalf("one more reading for the new step, got %d", reads)
	}
	write(`{"type":"step_st`)
	r.read(out, fetch)
	if reads != 2 {
		t.Fatalf("a partial line is no step, got %d", reads)
	}
	write(`art"}` + "\n")
	r.read(out, fetch)
	if reads != 3 {
		t.Fatalf("the completed line is a step, got %d", reads)
	}
	write(`{"type":"step_start"}` + "\n")
	failing := func() ([]sessionMessage, error) { reads++; return nil, errors.New("down") }
	if _, ok := r.read(out, failing); ok {
		t.Fatal("a failed reading is reported")
	}
	r.read(out, fetch)
	if reads != 5 {
		t.Fatalf("got %d", reads)
	}
}

func TestStepReadRestartsOnAShrunkStream(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "t.out")
	_ = os.WriteFile(out, []byte(`{"type":"step_start"}`+"\n"+`{"type":"step_start"}`+"\n"), 0o600)
	r := &stepRead{}
	if r.advance(out) != 2 {
		t.Fatal("two steps")
	}
	_ = os.WriteFile(out, []byte(`{"type":"step_start"}`+"\n"), 0o600)
	if n := r.advance(out); n != 1 {
		t.Fatalf("the replaced stream counts from 0: %d", n)
	}
}

func TestAnsweredFallsBackToTheOutput(t *testing.T) {
	t.Parallel()
	msgs, _ := parseMessages([]byte(listing))
	out := filepath.Join(t.TempDir(), "t.out")
	_ = os.WriteFile(out, []byte(strings.Join(enteredLines("ses_x", msgs), "\n")+"\n"), 0o600)
	p := &serverPort{url: "http://127.0.0.1:1", pw: "pw", sid: "ses_x", out: out, reads: &stepRead{},
		hc: &http.Client{Transport: fakeTransport(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("down")
		})}}
	if h := handsSeen(markersAsMsgs(p.Markers())); !h[h1] || h[h2] {
		t.Fatalf("%v", h)
	}
}
