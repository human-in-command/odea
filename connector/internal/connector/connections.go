// Sent at each heartbeat, not with the 10-minute accounts round: an unreadable quota once
// hid a 3 h 35 breakdown. Pushed on change, else every ConnectionsReminderS (a lost push, a
// restarted Odea); an Odea without the route (404 or 405) is retried every ConnectionsAgeS.
package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
)

var (
	ConnectionsS         = 20 * time.Second
	ConnectionsReminderS = 5 * time.Minute
	ConnectionsAgeS      = 30 * time.Minute
)

type ToolConnectionView struct {
	Tool      string  `json:"tool"`
	State     string  `json:"state"`
	Since     *string `json:"since"`
	ExpiresOn *string `json:"expires_on"`
	Reconnect bool    `json:"reconnect,omitempty"`
	Reason    string  `json:"reason,omitempty"`
	Source    string  `json:"source,omitempty"`
	Pending   *int    `json:"pending,omitempty"`
}

type putToolConnectionsBody struct {
	ToolConnections []ToolConnectionView `json:"tool_connections"`
}

func dateOrNone(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format("2006-01-02T15:04:05.000Z")
	return &s
}

func (c *Connector) ConnectionsView() []ToolConnectionView {
	servedTools := map[string]bool{}
	for _, n := range c.ServedTools() {
		servedTools[n] = true
	}
	out := []ToolConnectionView{}
	outage := false
	defer func() { c.reconnectableOutage.Store(outage) }()
	for _, o := range c.Tools {
		cx, ok := o.(contract.Connection)
		if !ok || !servedTools[o.Name()] {
			continue
		}
		e := readConnection(cx)
		item := ToolConnectionView{
			Tool:      o.Name(),
			State:     e.State,
			Since:     dateOrNone(e.Since),
			ExpiresOn: dateOrNone(e.ExpiresAt),
		}
		if _, ok := o.(contract.Reconnection); ok {
			item.Reconnect = true
			outage = outage || e.State == contract.Disconnected
		}
		if e.Reason != "" {
			item.Reason = contract.Prefix(e.Reason, 300)
		}
		if e.Source != "" {
			item.Source = contract.Prefix(e.Source, 200)
		}
		if e.Pending >= 0 {
			p := e.Pending
			item.Pending = &p
		}
		out = append(out, item)
	}
	return out
}

func readConnection(cx contract.Connection) (e contract.ConnectionState) {
	defer func() {
		if r := recover(); r != nil {
			e = contract.ConnectionState{State: contract.Unknown, Reason: fmt.Sprintf("read panicked (%T)", r), Pending: -1}
		}
	}()
	return cx.Connection()
}

func reconnectedTools(before map[string]string, view []ToolConnectionView) []string {
	var out []string
	for _, item := range view {
		if item.Tool != "" && item.State == contract.Connected && before[item.Tool] == contract.Disconnected {
			out = append(out, item.Tool)
		}
	}
	return out
}

func connectionStates(view []ToolConnectionView) map[string]string {
	out := map[string]string{}
	for _, item := range view {
		out[item.Tool] = item.State
	}
	return out
}

// Tools that came back forget the model list read while they were cut, and Odea gets the new
// one at once (the declaration otherwise comes every hour).
func (c *Connector) refreshModelsOf(tools []string) {
	refreshed := false
	for _, o := range c.Tools {
		for _, name := range tools {
			if r, ok := o.(contract.ModelsRefresher); ok && o.Name() == name {
				r.RefreshModels()
				refreshed = true
			}
		}
	}
	if refreshed {
		if err := c.Declare(); err != nil {
			c.Journal("models: declaration after a reconnection: " + err.Error())
		}
	}
}

func connectionsSignature(view []ToolConnectionView) string {
	b, _ := json.Marshal(view)
	return string(b)
}

// missingRoute: Odea does not know the route yet (older server).
func missingRoute(err error) bool {
	var r *api.Refusal
	return errors.As(err, &r) && (r.Code == 404 || r.Code == 405)
}

func (c *Connector) ConnectionsLoop() {
	var said string
	var saidAt, agedAt time.Time
	inError := false
	before := map[string]string{}
	for {
		view := c.ConnectionsView()
		c.refreshModelsOf(reconnectedTools(before, view))
		before = connectionStates(view)
		sig := connectionsSignature(view)
		now := time.Now()
		ready := agedAt.IsZero() || now.Sub(agedAt) >= ConnectionsAgeS
		if len(view) > 0 && ready && (sig != said || now.Sub(saidAt) >= ConnectionsReminderS) {
			_, err := c.callRaw("PUT", "/api/v3/connector/tool-connections", putToolConnectionsBody{ToolConnections: view})
			switch {
			case err == nil:
				said, saidAt, agedAt = sig, now, time.Time{}
				if inError {
					c.Journal("connections: restored")
				}
				inError = false
			case missingRoute(err):
				if agedAt.IsZero() {
					c.Journal("connections: Odea does not yet support PUT /api/v3/connector/tool-connections; retrying in " +
						ConnectionsAgeS.String())
				}
				agedAt = now
			default:
				if !inError {
					c.Journal("connections: " + err.Error())
				}
				inError = true
			}
		}
		time.Sleep(ConnectionsS)
	}
}
