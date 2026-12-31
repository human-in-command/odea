package connector

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const helperText = "print-the-helper-key"

func commandsConnector(t *testing.T, status int, body string) (*Connector, *[]string, *int) {
	t.Helper()
	calls := 0
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	journal := []string{}
	return &Connector{URL: "memory://odea", token: "machine-token", Conf: &config.MachineConfig{}, Machine: machine.LocalePath(),
		Journal: func(line string) { journal = append(journal, line) },
		repos:   map[string]repos{}, choices: Choices{}, rules: &contract.Rules{}}, &journal, &calls
}

func helperCommands() []apiv3.ProjectCommand {
	return []apiv3.ProjectCommand{{Server: "tracker", Command: helperText, URL: "https://one.example/mcp"}}
}

func TestProjectCommandGateRunsOnlyWhatTheServerApproved(t *testing.T) {
	fingerprint := apiv3.ProjectCommandsFingerprint(helperCommands())
	verdict := func(state, print string) string {
		return `{"verdicts":[{"state":"` + state + `","fingerprint":"` + print + `"}]}`
	}
	cases := map[string]struct {
		status  int
		body    string
		allowed bool
	}{
		"approved":            {http.StatusOK, verdict("approved", fingerprint), true},
		"other fingerprint":   {http.StatusOK, verdict("approved", "older"), false},
		"pending":             {http.StatusOK, verdict("pending", fingerprint), false},
		"changed":             {http.StatusOK, verdict("changed", fingerprint), false},
		"no verdict":          {http.StatusOK, `{"verdicts":[]}`, false},
		"unreadable":          {http.StatusOK, `[`, false},
		"server without it":   {http.StatusNotFound, `{}`, false},
		"server in a failure": {http.StatusInternalServerError, `{}`, false},
	}
	for name, tc := range cases {
		connector, _, _ := commandsConnector(t, tc.status, tc.body)
		err := connector.ProjectCommandGate(t.TempDir(), helperCommands())
		if tc.allowed {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.Is(contract.ProjectMCPFailure("/repo", err), contract.ProjectCommandsRefusal) {
			t.Errorf("%s: err = %v, want the typed refusal", name, err)
		} else if strings.Contains(err.Error(), helperText) {
			t.Errorf("%s: the refusal carries the command", name)
		}
	}
}

func TestDeclaredProjectCommandsStayOutOfTheJournal(t *testing.T) {
	folder := machine.RealPath(t.TempDir())
	connector, journal, calls := commandsConnector(t, http.StatusInternalServerError, `{}`)
	connector.choices = Choices{"repositories": {folder: "confirmed"}}
	file := filepath.Join(folder, ".mcp.json")
	write := func(raw string) {
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"mcpServers":{"plain":{"type":"http","url":"https://one.example/mcp"}}}`)
	connector.declareProjectCommands()
	if *calls != 0 {
		t.Fatalf("a file without helper made %d calls", *calls)
	}
	write(`{"mcpServers":{"tracker":{"type":"http","url":"https://one.example/mcp","headersHelper":"` + helperText + `"}}}`)
	connector.declareProjectCommands()
	if *calls != 1 || len(*journal) != 1 {
		t.Fatalf("calls = %d, journal = %v", *calls, *journal)
	}
	if strings.Contains((*journal)[0], helperText) {
		t.Fatal("the journal carries the command")
	}
}

func TestDeclaredAndLaunchedProjectCommandsNameTheSameProject(t *testing.T) {
	folder := machine.RealPath(t.TempDir())
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("no symbolic link here: %v", err)
	}
	raw := `{"mcpServers":{"tracker":{"type":"http","url":"https://one.example/mcp","headersHelper":"` + helperText + `"}}}`
	if err := os.WriteFile(filepath.Join(folder, ".mcp.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	connector, _, _ := commandsConnector(t, http.StatusOK, `{}`)
	connector.choices = Choices{"repositories": {link: "confirmed"}}
	var sent []apiv3.ProjectCommandsEntry
	approved := map[string]bool{}
	api.Transport = &http.Transport{}
	api.Transport.RegisterProtocol("memory", inMemory(func(request *http.Request) (*http.Response, error) {
		var report apiv3.ProjectCommandsReport
		if err := json.NewDecoder(request.Body).Decode(&report); err != nil {
			return nil, err
		}
		var answer apiv3.ProjectCommandsVerdicts
		for _, entry := range report.Projects {
			sent = append(sent, entry)
			state := apiv3.ProjectCommandsPending
			if approved[entry.Project+"|"+entry.Folder] {
				state = apiv3.ProjectCommandsApproved
			}
			answer.Verdicts = append(answer.Verdicts, apiv3.ProjectCommandsVerdict{
				Folder: entry.Folder, Fingerprint: apiv3.ProjectCommandsFingerprint(entry.Commands), State: state})
		}
		body, err := json.Marshal(answer)
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, err
	}))

	connector.declareProjectCommands()
	if len(sent) != 1 || sent[0].Project != folder || sent[0].Folder != folder {
		t.Fatalf("declared = %+v, want %s", sent, folder)
	}
	approved[sent[0].Project+"|"+sent[0].Folder] = true
	for _, launched := range []string{link, folder} {
		if err := connector.ProjectCommandGate(launched, sent[0].Commands); err != nil {
			t.Errorf("%s: %v", launched, err)
		}
	}
}
