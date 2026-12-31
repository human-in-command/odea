package zcode

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/incidents"
)

type incidentRoundTripFunc func(*http.Request) (*http.Response, error)

func (f incidentRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakeEmptyTurnEngine struct {
	events chan Event
}

func (f *fakeEmptyTurnEngine) Call(_ context.Context, _ string, _ any) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}
func (f *fakeEmptyTurnEngine) Events() <-chan Event { return f.events }
func (f *fakeEmptyTurnEngine) LastError() string    { return "" }
func (f *fakeEmptyTurnEngine) Close()               {}
func (f *fakeEmptyTurnEngine) Alive() bool          { return true }

func TestEmptyTurnReportsIncident(t *testing.T) {
	prev := incidents.Default()
	defer incidents.SetDefault(prev)

	gotCh := make(chan incidents.Incident, 1)
	rep := incidents.New("https://odea.example.test", func() string { return "tok" }, "box-1")
	rep.HTTP = &http.Client{
		Transport: incidentRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			var inc incidents.Incident
			_ = json.Unmarshal(raw, &inc)
			gotCh <- inc
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(strings.NewReader(`{"accepted":1}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	incidents.SetDefault(rep)

	evCh := make(chan Event, 1)
	endCh := make(chan string, 1)
	mt := &heldEngine{
		m:    &fakeEmptyTurnEngine{events: evCh},
		ends: map[string]chan string{"sess_empty_1": endCh},
	}
	go mt.follow()

	evCh <- Event{
		Type:      "turn.completed",
		SessionID: "sess_empty_1",
		Payload:   json.RawMessage(`{"response": "", "tokenCount": 0}`),
	}
	close(evCh)

	select {
	case verdict := <-endCh:
		if !strings.HasPrefix(verdict, "echec ") {
			t.Fatalf("verdict = %q, want failure prefix", verdict)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for turn verdict")
	}

	select {
	case inc := <-gotCh:
		if inc.Kind != incidents.KindEmptyTurn {
			t.Errorf("incident kind = %q, want %q", inc.Kind, incidents.KindEmptyTurn)
		}
		if inc.Tool != "zcode" {
			t.Errorf("incident tool = %q, want zcode", inc.Tool)
		}
		if inc.SessionCode != "" || !strings.Contains(string(inc.Details), `"session_key":"sess_empty_1"`) {
			t.Errorf("incident session_code = %q, details = %s, want the key in details only", inc.SessionCode, inc.Details)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for empty_turn incident report")
	}
}
