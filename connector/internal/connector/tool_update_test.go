package connector

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type fakeClock struct{ at, start time.Time }

func (f *fakeClock) clock() toolClock {
	return toolClock{now: func() time.Time { return f.at }, sleep: func(d time.Duration) { f.at = f.at.Add(d) }}
}

func TestAwaitRest(t *testing.T) {
	for name, c := range map[string]struct {
		restAfter time.Duration
		rested    bool
		waited    time.Duration
	}{
		"at rest at once":         {0, true, 0},
		"at rest after 3 minutes": {3 * time.Minute, true, 3 * time.Minute},
		"never at rest":           {time.Hour, false, toolRestLimit},
	} {
		f := &fakeClock{}
		rest := func() (func(), bool) { return func() {}, f.at.Sub(f.start) >= c.restAfter }
		_, rested := awaitRest(rest, f.clock(), toolRestLimit, toolRestEvery)
		if rested != c.rested || f.at.Sub(f.start) != c.waited {
			t.Errorf("%s: rested %v after %s", name, rested, f.at.Sub(f.start))
		}
	}
}

type updateTool struct {
	plainTool
	version, next string
	err           error
	inFlight      []string
	updates       int
	refreshed     bool
	duringUpdate  func()
}

func (u *updateTool) DetectInstallation() (*contract.Installation, error) {
	return &contract.Installation{Binary: "/nowhere/tool", Version: u.version}, nil
}
func (*updateTool) AvailableVersion(*contract.Installation) (contract.Release, error) {
	return contract.Release{}, nil
}
func (*updateTool) AvailableVersionCondition(*contract.Installation) string { return "" }
func (*updateTool) UpdateCondition(*contract.Installation) string           { return "" }
func (u *updateTool) Update(*contract.Installation) (string, error) {
	u.updates++
	if u.duringUpdate != nil {
		u.duringUpdate()
	}
	if u.err == nil {
		u.version = u.next
	}
	return "", u.err
}
func (u *updateTool) TurnsInFlight() []string { return u.inFlight }
func (u *updateTool) RefreshModels()          { u.refreshed = true }

func updatingConnector(t *testing.T, tool *updateTool) *Connector {
	t.Helper()
	c := actionsConnector(t, tool, t.TempDir())
	c.URL = "http://127.0.0.1:1"
	c.toolClock = (&fakeClock{}).clock()
	return c
}

func TestUpdateHeldTool(t *testing.T) {
	for name, c := range map[string]struct {
		next      string
		err       error
		cause     apiv3.ToolUpdateFailure
		refreshed bool
	}{
		"new version":    {"2.0.0", nil, "", true},
		"same version":   {"1.0.0", nil, apiv3.ToolUpdateVersionUnchanged, false},
		"failed command": {"2.0.0", errors.New("update failed: /home/someone"), apiv3.ToolUpdateFailed, false},
		"no version":     {"", nil, apiv3.ToolUpdateFailed, false},
	} {
		tool := &updateTool{version: "1.0.0", next: c.next, err: c.err}
		conn := updatingConnector(t, tool)
		got := conn.updateHeldTool("1", tool.Name(), tool, tool)
		if got.Cause != c.cause || got.VersionBefore != "1.0.0" || tool.refreshed != c.refreshed {
			t.Errorf("%s: %+v, refreshed %v", name, got, tool.refreshed)
		}
	}
}

func TestBusyToolIsNotUpdated(t *testing.T) {
	tool := &updateTool{version: "1.0.0", inFlight: []string{"turn"}}
	res := updatingConnector(t, tool).runToolUpdate("1", tool.Name(), tool)
	got, _ := res.Data.(apiv3.ToolUpdateResult)
	if res.Status != "failed" || res.Detail != nil || got.Cause != apiv3.ToolUpdateToolBusy || tool.updates != 0 {
		t.Errorf("%+v, %d updates", res, tool.updates)
	}
}

func (*updateTool) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return &contract.LocalSession{Key: ref.SessionKey}, nil
}

type activeUpdateTool struct {
	*updateTool
	state string
}

func (a activeUpdateTool) ReadActivity(*contract.LocalSession) (contract.Activity, bool, error) {
	return contract.Activity{State: a.state}, true, nil
}
func (activeUpdateTool) ReadActivityCondition(*contract.LocalSession) string { return "" }

func TestRunToolUpdateReadsOnlyThatToolsSessions(t *testing.T) {
	for name, c := range map[string]struct {
		sessionTool, state string
		updates            int
	}{
		"its session is working":    {"fake", contract.ActivityWorking, 0},
		"its session is waiting":    {"fake", contract.ActivityWaiting, 0},
		"its session is idle":       {"fake", contract.ActivityIdle, 1},
		"another tool never delays": {"other", contract.ActivityWorking, 1},
	} {
		declared := 0
		before := api.Transport
		api.Transport = &http.Transport{}
		api.Transport.RegisterProtocol("memory", inMemory(func(request *http.Request) (*http.Response, error) {
			body := []byte("{}")
			if request.Method == http.MethodPut {
				declared++
			} else {
				body, _ = json.Marshal(apiv3.ConnectorSessionsResponse{
					Sessions: []apiv3.Session{{SessionID: 1, AgentType: c.sessionTool}}})
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(body)),
			}, nil
		}))
		base := &updateTool{version: "1.0.0", next: "2.0.0"}
		tool := activeUpdateTool{base, c.state}
		conn := actionsConnector(t, tool, t.TempDir())
		conn.URL = "memory://odea.invalid"
		conn.toolClock = (&fakeClock{}).clock()
		released := 0
		conn.OnToolReleased = func() { released++ }
		base.duringUpdate = func() {
			if _, free := conn.UseTool("fake"); free {
				t.Errorf("%s: the tool is usable during its update", name)
			}
		}

		conn.runToolUpdate("1", "fake", tool)

		if base.updates != c.updates || declared != c.updates || released != c.updates {
			t.Errorf("%s: %d updates, %d declarations, %d releases", name, base.updates, declared, released)
		}
		if _, free := conn.UseTool("fake"); !free {
			t.Errorf("%s: the tool stays held", name)
		}
		api.Transport = before
	}
}

func TestToolHoldStopsOnlyThatToolAndLifts(t *testing.T) {
	var holds toolHolds
	release, ok := holds.tryUse("fake")
	if !ok {
		t.Fatal("a free tool must be usable")
	}
	if _, ok := holds.hold("fake"); ok {
		t.Fatal("a tool in use must not be held")
	}
	release()
	lift, ok := holds.hold("fake")
	if !ok {
		t.Fatal("a free tool must be held")
	}
	if _, ok := holds.tryUse("fake"); ok {
		t.Error("a held tool must not be used")
	}
	if _, ok := holds.tryUse("other"); !ok {
		t.Error("another tool must stay usable")
	}
	resumed := make(chan struct{})
	go func() {
		holds.use("fake")()
		close(resumed)
	}()
	lift()
	select {
	case <-resumed:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting use never resumed")
	}
}
