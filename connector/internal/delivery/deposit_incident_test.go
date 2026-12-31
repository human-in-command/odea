package delivery

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"odea/connector/internal/incidents"
)

type captureIncident func(*http.Request) (*http.Response, error)

func (capture captureIncident) RoundTrip(r *http.Request) (*http.Response, error) { return capture(r) }

func TestWakeFailureIncidentNamesTheSessionNumber(t *testing.T) {
	bodies := make(chan []byte, 1)
	previous := incidents.Default()
	defer incidents.SetDefault(previous)
	reporter := incidents.New("https://odea.example.test", func() string { return "token" }, "laptop")
	reporter.HTTP = &http.Client{Transport: captureIncident(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		bodies <- raw
		return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody}, nil
	})}
	incidents.SetDefault(reporter)

	deliverer := &Deliverer{Clock: func() float64 { return 1 }}
	deliverer.failure(&Served{SessionID: 42, Tool: "claude-code", Key: "session-key"}, "refused")

	select {
	case raw := <-bodies:
		var got incidents.Incident
		if err := json.Unmarshal(raw, &got); err != nil || got.SessionID != 42 || got.SessionCode != "" {
			t.Fatalf("incident = %s (%v), want session_id 42 and no session_code", raw, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no incident reported")
	}
}
