package connector

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/v3fake"
)

type fakeConnTool struct {
	name  string
	state contract.ConnectionState
}

func (t *fakeConnTool) Name() string      { return t.name }
func (t *fakeConnTool) ShortName() string { return t.name }
func (t *fakeConnTool) Label() string     { return t.name }
func (t *fakeConnTool) DetectInstallation() (*contract.Installation, error) {
	return &contract.Installation{Tool: t.name}, nil
}
func (t *fakeConnTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, &contract.No{Reason: "none"}
}
func (t *fakeConnTool) Version(*contract.LocalSession) string { return "1.0" }
func (t *fakeConnTool) Connection() contract.ConnectionState  { return t.state }
func (t *fakeConnTool) Reconnect() (contract.Login, error)    { return nil, nil }

type fakeConnNoReconnectTool struct {
	name  string
	state contract.ConnectionState
}

func (t *fakeConnNoReconnectTool) Name() string      { return t.name }
func (t *fakeConnNoReconnectTool) ShortName() string { return t.name }
func (t *fakeConnNoReconnectTool) Label() string     { return t.name }
func (t *fakeConnNoReconnectTool) DetectInstallation() (*contract.Installation, error) {
	return &contract.Installation{Tool: t.name}, nil
}
func (t *fakeConnNoReconnectTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, &contract.No{Reason: "none"}
}
func (t *fakeConnNoReconnectTool) Version(*contract.LocalSession) string { return "1.0" }
func (t *fakeConnNoReconnectTool) Connection() contract.ConnectionState  { return t.state }

func TestConnectionsViewPresenceAndPendingZero(t *testing.T) {
	since := time.Date(2026, 12, 20, 10, 0, 0, 123000000, time.UTC)
	expires := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	c := &Connector{
		Tools: []contract.Tool{
			&fakeConnTool{
				name: "claude-code",
				state: contract.ConnectionState{
					State:     contract.Disconnected,
					Since:     since,
					ExpiresAt: expires,
					Reason:    "expired token",
					Source:    "credentials",
					Pending:   0,
				},
			},
			&fakeConnNoReconnectTool{
				name: "codex",
				state: contract.ConnectionState{
					State:   contract.Connected,
					Pending: -1,
				},
			},
		},
		states: map[string]string{
			"claude-code": "confirmed",
			"codex":       "confirmed",
		},
	}

	view := c.ConnectionsView()
	if len(view) != 2 {
		t.Fatalf("ConnectionsView len = %d, want 2", len(view))
	}
	if !c.reconnectableOutage.Load() {
		t.Fatal("expected reconnectableOutage to be true")
	}

	firstBytes, err := json.Marshal(view[0])
	if err != nil {
		t.Fatal(err)
	}
	wantFirst := `{"tool":"claude-code","state":"disconnected","since":"2026-12-20T10:00:00.123Z","expires_on":"2026-12-21T10:00:00.000Z","reconnect":true,"reason":"expired token","source":"credentials","pending":0}`
	if string(firstBytes) != wantFirst {
		t.Fatalf("first entry =\n%s\nwant\n%s", string(firstBytes), wantFirst)
	}

	secondBytes, err := json.Marshal(view[1])
	if err != nil {
		t.Fatal(err)
	}
	wantSecond := `{"tool":"codex","state":"connected","since":null,"expires_on":null}`
	if string(secondBytes) != wantSecond {
		t.Fatalf("second entry =\n%s\nwant\n%s", string(secondBytes), wantSecond)
	}

	sig := connectionsSignature(view)
	wantSig := "[" + wantFirst + "," + wantSecond + "]"
	if sig != wantSig {
		t.Fatalf("connectionsSignature =\n%s\nwant\n%s", sig, wantSig)
	}

	body := putToolConnectionsBody{ToolConnections: view}
	v3fake.Route(t, "PUT", "/api/v3/connector/tool-connections")
	if raw, err := json.Marshal(body); err != nil || !strings.HasPrefix(string(raw), `{"tool_connections":[`) {
		t.Fatalf("putToolConnectionsBody: %s %v", raw, err)
	}
	if got := dateOrNone(time.Time{}); got != nil {
		t.Fatalf("dateOrNone(zero) = %v, want nil", got)
	}
	if got := dateOrNone(since); got == nil || !strings.HasSuffix(*got, ".123Z") {
		t.Fatalf("dateOrNone(since) = %v", got)
	}
}
