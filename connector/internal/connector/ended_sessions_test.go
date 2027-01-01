package connector

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/connector/internal/sessionsecrets"
	"odea/shared/apiv3"
)

func TestSessionEndedByActionIsClosedWhenOdeaListsItAgain(t *testing.T) {
	store := sessionsecrets.Open(sessionsecrets.Config{
		Path: filepath.Join(t.TempDir(), "session_secrets.json"),
		Rand: &secretTestRand{},
	})
	declare := func(key string, session int64) {
		if _, err := store.Prepare("claude-code", key); err != nil {
			t.Fatal(err)
		}
		if err := store.Confirm("claude-code", key, session); err != nil {
			t.Fatal(err)
		}
	}
	const replaced = "44444444-dddd-4ddd-8ddd-444444444444"
	declare(replaced, 42)
	declare("untouched", 43)

	var deleted []*http.Request
	reportStatus := http.StatusConflict
	closing := make(chan struct{}, 4)
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(request *http.Request) (*http.Response, error) {
		if request.Method == http.MethodDelete {
			deleted = append(deleted, request)
			closing <- struct{}{}
		}
		body := `{}`
		if request.Method == http.MethodGet && request.URL.Path == "/api/v3/connector/sessions" {
			body = `{"machine":"m","sessions":[` +
				`{"session_id":42,"session_key":"` + replaced + `","agent_type":"claude-code"},` +
				`{"session_id":43,"session_key":"untouched","agent_type":"claude-code"}]}`
		}
		status := http.StatusOK
		if strings.HasSuffix(request.URL.Path, "/result") {
			status = reportStatus
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}))

	tool, _ := throwawayClaude(t)
	service := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	service.Secrets = store
	service.Tools = claudeConnector(t, fakeOutsideEndTool{tool}).Tools
	round := func() []ServedSession {
		listed, err := service.ReadSessions()
		if err != nil {
			t.Fatal(err)
		}
		return service.closeEndedSessions(listed)
	}

	if open := round(); len(open) != 2 || len(deleted) != 0 {
		t.Fatalf("before the end: open = %d, deleted = %d", len(open), len(deleted))
	}

	end := endAction("key", replaced, nil, nil)
	end.Parameters = []byte(strings.Replace(string(end.Parameters), "{", `{"session_id":42,`, 1))
	served := claudeConnector(t, fakeOutsideEndTool{tool})
	served.Secrets, served.URL = store, service.URL
	terminate := decodedAction{idStr: "7", idNum: 7, hasID: true, typ: apiv3.ActionSessionTerminate, params: end.Parameters}
	served.performAction(terminate)
	if open := round(); len(open) != 2 || len(deleted) != 0 {
		t.Fatalf("report refused: open = %d, deleted = %d", len(open), len(deleted))
	}
	reportStatus = http.StatusOK
	served.performAction(terminate)

	hour := 3600.0
	service.Metrics = &hour
	go service.SessionsLoop()
	select {
	case <-closing:
	case <-time.After(10 * time.Second):
		t.Fatal("the sessions round did not close the ended session")
	}
	if got := deleted[0]; got.URL.Path != "/api/v3/sessions/42" || got.Header.Get("X-Odea-Session") != "" {
		t.Fatalf("closing call = %s %v", got.URL.Path, got.Header)
	}

	if _, err := store.Prepare("claude-code", replaced); err != nil {
		t.Fatal(err)
	}
	if open := round(); len(open) != 2 || len(deleted) != 1 {
		t.Fatalf("declaration in flight: open = %d, deleted = %d", len(open), len(deleted))
	}

	declare(replaced, 45)
	service.MarkSessionEnded("claude-code", replaced, 45)
	if open := round(); len(open) != 1 || len(deleted) != 2 {
		t.Fatalf("earlier number of an ended conversation: open = %d, deleted = %d", len(open), len(deleted))
	}

	declare(replaced, 42)
	if open := round(); len(open) != 2 || len(deleted) != 2 {
		t.Fatalf("declared again: open = %d, deleted = %d", len(open), len(deleted))
	}
}
