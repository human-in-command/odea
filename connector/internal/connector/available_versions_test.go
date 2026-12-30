package connector

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

type fakeUpdater struct {
	mu    sync.Mutex
	calls int
	read  func() (string, error)
	cond  string
	next  *contract.NewerMajor
}

func (*fakeUpdater) Name() string      { return "fake" }
func (*fakeUpdater) ShortName() string { return "fake" }
func (*fakeUpdater) Label() string     { return "Fake" }
func (*fakeUpdater) DetectInstallation() (*contract.Installation, error) {
	return nil, nil
}
func (*fakeUpdater) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (*fakeUpdater) Version(*contract.LocalSession) string { return "" }

func (u *fakeUpdater) AvailableVersion(*contract.Installation) (contract.Release, error) {
	u.mu.Lock()
	u.calls++
	read := u.read
	u.mu.Unlock()
	version, err := read()
	return contract.Release{Version: version, NewerMajor: u.next}, err
}

func (u *fakeUpdater) AvailableVersionCondition(*contract.Installation) string { return u.cond }
func (*fakeUpdater) Update(*contract.Installation) (string, error)             { return "", nil }
func (*fakeUpdater) UpdateCondition(*contract.Installation) string             { return "" }

func (u *fakeUpdater) callCount() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.calls
}

func (u *fakeUpdater) setRead(read func() (string, error)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.read = read
}

type plainTool struct{}

func (plainTool) Name() string      { return "fake" }
func (plainTool) ShortName() string { return "fake" }
func (plainTool) Label() string     { return "Fake" }
func (plainTool) DetectInstallation() (*contract.Installation, error) {
	return nil, nil
}
func (plainTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (plainTool) Version(*contract.LocalSession) string { return "" }

type clockFake struct {
	mu sync.Mutex
	at time.Time
}

func (f *clockFake) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.at
}

func (f *clockFake) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.at = f.at.Add(d)
}

var testStart = time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

func answer(version string, err error) func() (string, error) {
	return func() (string, error) { return version, err }
}

func newAvailableConnector(tool contract.Tool, clk *clockFake) *Connector {
	conn := &Connector{
		Conf:          &config.MachineConfig{},
		Journal:       func(string) {},
		Tools:         []contract.Tool{tool},
		states:        map[string]string{"fake": "confirmed"},
		installations: map[string]*contract.Installation{"fake": {Tool: "fake", Binary: "/nowhere/fake", Version: "1.0.0"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{},
	}
	conn.availableVersions.now = clk.now
	return conn
}

func declaredEntry(conn *Connector) DeclarationInstallation {
	return conn.buildDeclarationInstallation("fake", false, nil, nil, nil)
}

func describeAvailable(e DeclarationInstallation) string {
	if e.AvailableVersion == nil {
		return "absent"
	}
	return *e.AvailableVersion
}

func TestAvailableVersionReadings(t *testing.T) {
	cases := []struct {
		name    string
		version string
		err     error
		want    string // "": unknown
	}{
		{"newer", "2.0.0", nil, "2.0.0"},
		{"same", "1.0.0", nil, "1.0.0"},
		{"older", "0.9.0", nil, "0.9.0"},
		{"v prefix stripped", "v2.0.1", nil, "2.0.1"},
		{"unreachable source", "", errors.New("connection refused"), ""},
		{"empty answer", "", nil, ""},
		{"unreadable answer", "<html>maintenance</html>", nil, ""},
		{"answer too long", strings.Repeat("1", maxAvailableVersion+1), nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clk := &clockFake{at: testStart}
			tool := &fakeUpdater{read: answer(tc.version, tc.err)}
			conn := newAvailableConnector(tool, clk)
			if !conn.checkAvailableVersion("fake", false, false) {
				t.Fatal("the first reading must take place")
			}
			if tool.callCount() != 1 {
				t.Fatalf("%d calls to the source, 1 expected", tool.callCount())
			}
			entry := declaredEntry(conn)
			if tc.want == "" {
				if entry.AvailableVersion != nil || entry.AvailableCheckedAt != nil {
					t.Fatalf("unknown version expected, got %s", describeAvailable(entry))
				}
				return
			}
			if entry.AvailableVersion == nil || *entry.AvailableVersion != tc.want {
				t.Fatalf("version %v, %q expected", entry.AvailableVersion, tc.want)
			}
			if entry.AvailableCheckedAt == nil || *entry.AvailableCheckedAt != "2026-12-30T09:00:00Z" {
				t.Fatalf("reading date %v, RFC 3339 expected", entry.AvailableCheckedAt)
			}
		})
	}
}

func TestAvailableVersionFailureMakesItUnknown(t *testing.T) {
	clk := &clockFake{at: testStart}
	tool := &fakeUpdater{read: answer("2.0.0", nil)}
	conn := newAvailableConnector(tool, clk)
	conn.checkAvailableVersion("fake", false, false)
	if e := declaredEntry(conn); e.AvailableVersion == nil {
		t.Fatal("the version read must be declared")
	}
	tool.setRead(answer("", errors.New("timeout")))
	clk.advance(25 * time.Hour)
	conn.checkAvailableVersion("fake", false, false)
	if e := declaredEntry(conn); e.AvailableVersion != nil || e.AvailableCheckedAt != nil {
		t.Fatalf("after a failure: unknown expected, got %s", describeAvailable(e))
	}
}

func TestAvailableVersionNoCallWhenExcludedOrAbsent(t *testing.T) {
	cases := []struct {
		name  string
		plain bool
		setup func(conn *Connector, tool *fakeUpdater)
	}{
		{"excluded", false, func(conn *Connector, _ *fakeUpdater) { conn.states["fake"] = "excluded" }},
		{"removed", false, func(conn *Connector, _ *fakeUpdater) { conn.states["fake"] = "removed" }},
		{"not confirmed", false, func(conn *Connector, _ *fakeUpdater) { conn.states["fake"] = "detected" }},
		{"absent", false, func(conn *Connector, _ *fakeUpdater) { delete(conn.installations, "fake") }},
		{"condition", false, func(_ *Connector, tool *fakeUpdater) { tool.cond = "managed by system package manager" }},
		{"no update interface", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clk := &clockFake{at: testStart}
			tool := &fakeUpdater{read: answer("2.0.0", nil)}
			var target contract.Tool = tool
			if tc.plain {
				target = plainTool{}
			}
			conn := newAvailableConnector(target, clk)
			if tc.setup != nil {
				tc.setup(conn, tool)
			}
			if conn.checkAvailableVersion("fake", true, false) {
				t.Fatal("no reading expected")
			}
			entry := declaredEntry(conn)
			if entry.AvailableVersion != nil {
				t.Fatalf("no declared version expected, got %s", describeAvailable(entry))
			}
			if tool.callCount() != 0 {
				t.Fatalf("%d calls to the source, 0 expected", tool.callCount())
			}
		})
	}
}

func TestAvailableVersionDailyCap(t *testing.T) {
	clk := &clockFake{at: testStart}
	tool := &fakeUpdater{read: answer("2.0.0", nil)}
	conn := newAvailableConnector(tool, clk)

	if !conn.checkAvailableVersion("fake", false, false) {
		t.Fatal("first reading expected")
	}
	clk.advance(time.Hour)
	if conn.checkAvailableVersion("fake", false, false) {
		t.Fatal("one hour later: no automatic reading")
	}
	clk.advance(23*time.Hour - time.Minute)
	if conn.checkAvailableVersion("fake", false, false) {
		t.Fatal("less than 24 h: no automatic reading")
	}
	if tool.callCount() != 1 {
		t.Fatalf("%d calls before 24 h, 1 expected", tool.callCount())
	}
	clk.advance(time.Minute)
	if !conn.checkAvailableVersion("fake", false, false) {
		t.Fatal("at 24 h: automatic reading expected")
	}
	if tool.callCount() != 2 {
		t.Fatalf("%d calls at 24 h, 2 expected", tool.callCount())
	}
}

func TestAvailableVersionFailedAttemptCountsForTheDay(t *testing.T) {
	clk := &clockFake{at: testStart}
	tool := &fakeUpdater{read: answer("", errors.New("unreachable"))}
	conn := newAvailableConnector(tool, clk)
	conn.checkAvailableVersion("fake", false, false)
	clk.advance(2 * time.Hour)
	if conn.checkAvailableVersion("fake", false, false) || tool.callCount() != 1 {
		t.Fatalf("a failure counts for the day: %d calls, 1 expected", tool.callCount())
	}
}

func TestAvailableVersionRequestReadsNow(t *testing.T) {
	clk := &clockFake{at: testStart}
	tool := &fakeUpdater{read: answer("2.0.0", nil)}
	conn := newAvailableConnector(tool, clk)
	conn.checkAvailableVersion("fake", false, false)

	clk.advance(time.Hour)
	if !conn.checkAvailableVersion("fake", true, false) {
		t.Fatal("on request: reading expected, even less than 24 h after the previous one")
	}
	if tool.callCount() != 2 {
		t.Fatalf("%d calls, 2 expected", tool.callCount())
	}

	tool.setRead(answer("2.1.0", nil))
	if !conn.RequestAvailableVersion("fake") {
		t.Fatal("RequestAvailableVersion: reading expected")
	}
	awaitReading(t, conn, "2.1.0")
}

func TestSlowReadingNeverBlocksTheDeclaration(t *testing.T) {
	clk := &clockFake{at: testStart}
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	tool := &fakeUpdater{read: func() (string, error) {
		started <- struct{}{}
		<-release
		return "2.0.0", nil
	}}
	conn := newAvailableConnector(tool, clk)

	done := make(chan DeclarationInstallation, 1)
	go func() { done <- declaredEntry(conn) }()
	var entry DeclarationInstallation
	select {
	case entry = <-done:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the declaration waits for the source's reading")
	}
	if entry.AvailableVersion != nil {
		t.Fatalf("while reading: unknown version expected, got %s", describeAvailable(entry))
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the background reading did not start")
	}

	declaredEntry(conn)
	if tool.callCount() != 1 {
		t.Fatalf("%d readings in progress, 1 expected", tool.callCount())
	}

	close(release)
	awaitReading(t, conn, "2.0.0")
}

func TestDeclaredVersionOmittedWhenUnknown(t *testing.T) {
	raw, err := json.Marshal(DeclarationInstallation{Tool: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "available_") {
		t.Fatalf("no available fields expected for an unknown version: %s", raw)
	}
	version, checked := "2.0.0", "2026-12-30T09:00:00Z"
	raw, err = json.Marshal(DeclarationInstallation{Tool: "fake", AvailableVersion: &version, AvailableCheckedAt: &checked})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"available_version":"2.0.0"`) || !strings.Contains(string(raw), `"available_checked_at":"2026-12-30T09:00:00Z"`) {
		t.Fatalf("expected available fields: %s", raw)
	}
}

func TestValidAvailableVersion(t *testing.T) {
	valid := []string{"2.0.0", "v2.0.0", " 1.2 ", "10.4.1-beta.2", "3.0.0+build_7"}
	invalid := []string{"", "v", "abc", "2.0.0 beta", "<html>", "1.0/../x", strings.Repeat("1", maxAvailableVersion+1)}
	for _, text := range valid {
		if !validAvailableVersion(text) {
			t.Errorf("%q should be valid", text)
		}
	}
	for _, text := range invalid {
		if validAvailableVersion(text) {
			t.Errorf("%q should be invalid", text)
		}
	}
}

func TestNewerMajorDeclared(t *testing.T) {
	cases := []struct {
		name     string
		next     contract.NewerMajor
		declared bool
	}{
		{"other package", contract.NewerMajor{Version: "v2.0.0", Package: "other", URL: "https://example.org"}, true},
		{"unreadable version", contract.NewerMajor{Version: "soon", Package: "other", URL: "https://example.org"}, false},
		{"not https", contract.NewerMajor{Version: "2.0.0", Package: "other", URL: "javascript:1"}, false},
		{"no package", contract.NewerMajor{Version: "2.0.0", URL: "https://example.org"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tool := &fakeUpdater{read: answer("1.0.0", nil), next: &tc.next}
			conn := newAvailableConnector(tool, &clockFake{at: testStart})
			conn.checkAvailableVersion("fake", false, false)
			entry := declaredEntry(conn)
			if !tc.declared {
				if entry.AvailableVersion != nil || entry.NewerMajor != nil {
					t.Fatalf("unknown expected, got %s", describeAvailable(entry))
				}
				return
			}
			raw, err := json.Marshal(entry)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"newer_major":{"version":"2.0.0","package":"other","url":"https://example.org"}`) {
				t.Fatalf("newer_major expected: %s", raw)
			}
		})
	}
}

func awaitReading(t *testing.T, conn *Connector, want string) {
	t.Helper()
	if done := conn.availableVersions.pending("fake"); done != nil {
		<-done
	}
	if r, _ := conn.availableVersions.declared("fake"); r.Version != want {
		t.Fatalf("version %q read, %q expected", r.Version, want)
	}
}
