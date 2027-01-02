package connector

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/toolcompat"
)

type versionSwitchTool struct {
	mu        sync.Mutex
	inst      *contract.Installation
	refreshed int
}

func (tool *versionSwitchTool) Name() string      { return "opencode" }
func (tool *versionSwitchTool) ShortName() string { return "opencode" }
func (tool *versionSwitchTool) Label() string     { return "OpenCode" }
func (tool *versionSwitchTool) TestedRange() toolcompat.VersionRange {
	return toolcompat.Tested("opencode")
}
func (tool *versionSwitchTool) AllMeans() map[string]contract.Means { return nil }
func (tool *versionSwitchTool) WhyNot() map[string]string           { return nil }
func (tool *versionSwitchTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (tool *versionSwitchTool) Version(*contract.LocalSession) string { return "" }
func (tool *versionSwitchTool) DetectInstallation() (*contract.Installation, error) {
	tool.mu.Lock()
	defer tool.mu.Unlock()
	if tool.inst == nil {
		return nil, nil
	}
	copyInst := *tool.inst
	return &copyInst, nil
}
func (tool *versionSwitchTool) RefreshModels() {
	tool.mu.Lock()
	tool.refreshed++
	tool.mu.Unlock()
}

func TestSyncLoopStateRedeclaresWhenToolVersionChangesBeforeHourlyTimer(t *testing.T) {
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()

	var mu sync.Mutex
	var declaredVersions []string
	var declaredMajors []string
	api.Transport.RegisterProtocol("memory", inMemory(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPut && req.URL.Path == "/api/v3/connector/installations" {
			var body struct {
				Installations []struct {
					Tool         string  `json:"tool"`
					Version      *string `json:"version"`
					VersionMajor string  `json:"version_major"`
				} `json:"installations"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Errorf("decode declaration: %v", err)
			}
			mu.Lock()
			for _, inst := range body.Installations {
				if inst.Tool == "opencode" && inst.Version != nil {
					declaredVersions = append(declaredVersions, *inst.Version)
					declaredMajors = append(declaredMajors, inst.VersionMajor)
				}
			}
			mu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"installations":[{"tool":"opencode","version":"ok"}]}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}))

	now := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	tool := &versionSwitchTool{
		inst: &contract.Installation{Tool: "opencode", Binary: "/bin/opencode", Version: "1.19.6"},
	}
	conn := &Connector{
		Conf:          &config.MachineConfig{},
		URL:           "memory://odea",
		token:         "tok",
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{tool},
		states:        map[string]string{"opencode": "confirmed"},
		installations: map[string]*contract.Installation{},
		repos:         map[string]repos{},
		rawRules:      &contract.Rules{EveryS: 3600},
		rules:         &contract.Rules{EveryS: 3600},
		discoveredAt:  time.Now(),
		toolClock:     toolClock{now: func() time.Time { return now }, sleep: func(time.Duration) {}},
		Journal:       func(string) {},
	}
	state := &loopState{
		loadedConf: time.Now(),
		lastOne:    time.Now(),
	}

	if err := conn.syncLoopState(state, nil); err != nil {
		t.Fatalf("first syncLoopState: %v", err)
	}
	mu.Lock()
	if len(declaredVersions) != 1 || declaredVersions[0] != "1.19.6" || declaredMajors[0] != "1" {
		t.Fatalf("after first tick = (%v, %v), want ([1.19.6], [1])", declaredVersions, declaredMajors)
	}
	mu.Unlock()

	now = now.Add(DetectS + time.Second)
	if err := conn.syncLoopState(state, nil); err != nil {
		t.Fatalf("unchanged syncLoopState: %v", err)
	}
	mu.Lock()
	if len(declaredVersions) != 1 {
		t.Fatalf("unchanged version must not spam declarations: got %v", declaredVersions)
	}
	mu.Unlock()

	tool.mu.Lock()
	tool.inst = &contract.Installation{Tool: "opencode", Binary: "/bin/opencode", Version: "2.7.0"}
	tool.mu.Unlock()
	now = now.Add(DetectS + time.Second)
	if err := conn.syncLoopState(state, nil); err != nil {
		t.Fatalf("changed syncLoopState: %v", err)
	}

	mu.Lock()
	gotVersions := append([]string(nil), declaredVersions...)
	gotMajors := append([]string(nil), declaredMajors...)
	mu.Unlock()
	if len(gotVersions) != 2 || gotVersions[1] != "2.7.0" || gotMajors[1] != "2" {
		t.Fatalf("after upgrade = (%v, %v), want second entry (2.7.0, 2)", gotVersions, gotMajors)
	}
	tool.mu.Lock()
	refreshed := tool.refreshed
	tool.mu.Unlock()
	if refreshed != 1 {
		t.Fatalf("RefreshModels calls = %d, want 1", refreshed)
	}
}
