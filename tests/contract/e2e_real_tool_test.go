package contract_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	e2eRole     = "e2e-developer"
	e2eModel    = "e2e-model"
	stateWait   = 60 * time.Second
	statePeriod = 250 * time.Millisecond
)

// waitFor polls until check is true. No step of the scenario sleeps for a fixed
// time: each one waits for the state it needs, with this bound.
func waitFor(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(stateWait)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("still waiting after %s for %s", stateWait, what)
		}
		time.Sleep(statePeriod)
	}
}

type e2eSession struct {
	id   int64
	code string
}

// realToolLifecycle plays the life of a session run by a tool: the real
// connector launches the fake `vibe`, which is then woken, asks a question,
// hands off and is ended.
func realToolLifecycle(t *testing.T, c *contractClient) {
	connBin := strings.TrimSpace(os.Getenv("ODEA_E2E_CONNECTOR_BIN"))
	fakeTool := strings.TrimSpace(os.Getenv("ODEA_E2E_FAKE_VIBE"))
	if connBin == "" || fakeTool == "" {
		t.Fatalf("ODEA_E2E_CONNECTOR_BIN and ODEA_E2E_FAKE_VIBE must be set")
	}

	// A short folder: the path of a Unix socket is limited to about 100 bytes.
	home, err := os.MkdirTemp("", "odea-e2e-")
	if err != nil {
		t.Fatalf("create the isolated home: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatalf("resolve the isolated home: %v", err)
	}
	root := filepath.Join(home, "work")
	repo := filepath.Join(root, "demo")
	binDir := filepath.Join(home, "bin")
	odeaDir := filepath.Join(home, ".odea")
	vibeDir := filepath.Join(home, ".vibe")
	for _, dir := range []string{repo, binDir, odeaDir, vibeDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	if err := os.Symlink(connBin, filepath.Join(binDir, "odea")); err != nil {
		t.Fatalf("put odea on the PATH: %v", err)
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "--quiet", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	// A vibe with no Mistral key is not launchable. This one is a placeholder:
	// the proxy below keeps the connector from sending it anywhere.
	if err := os.WriteFile(filepath.Join(vibeDir, ".env"), []byte("MISTRAL_API_KEY=placeholder\n"), 0o600); err != nil {
		t.Fatalf("write the key of the fake tool: %v", err)
	}

	// Enrol the machine.
	machine := uniqueName("e2e-tool")
	enrolled := c.do(t, http.MethodPost, "/api/v3/enroll", authNone(),
		withJSON(t, map[string]any{"machine": machine, "account": c.adminLogin}))
	enrolled.RequireStatus(t, http.StatusCreated)
	c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/admin/enrollments/%s/approve", mustString(t, enrolled.JSONMap(t), "user_code")),
		c.authOperator(t), withJSON(t, map[string]any{})).RequireStatus(t, http.StatusOK)
	granted := c.do(t, http.MethodPost, "/api/v3/enroll/token", authNone(),
		withJSON(t, map[string]any{"device_code": mustString(t, enrolled.JSONMap(t), "device_code")}))
	granted.RequireStatus(t, http.StatusOK)

	tokenPath := filepath.Join(odeaDir, "token")
	if err := os.WriteFile(tokenPath, []byte(mustString(t, granted.JSONMap(t), "token")+"\n"), 0o600); err != nil {
		t.Fatalf("write the machine token: %v", err)
	}
	config, err := json.Marshal(map[string]any{
		"url":        c.baseURL,
		"token_file": tokenPath,
		"discovery":  map[string]any{"roots": []string{root}},
		"tools":      map[string]any{"vibe": map[string]any{"binary": fakeTool, "models": []string{e2eModel}}},
	})
	if err != nil {
		t.Fatalf("marshal the connector config: %v", err)
	}
	configPath := filepath.Join(odeaDir, "config.json")
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		t.Fatalf("write the connector config: %v", err)
	}

	logPath := strings.TrimSpace(os.Getenv("ODEA_E2E_TOOL_CONNECTOR_LOG"))
	if logPath == "" {
		logPath = filepath.Join(home, "connector.log")
	}
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("create the connector log: %v", err)
	}
	daemon := exec.Command(connBin, "connector", "--config", configPath)
	daemon.Env = []string{
		"HOME=" + home,
		"PATH=" + binDir + ":/usr/bin:/bin",
		"ODEA_SOCKET=" + filepath.Join(home, "s.sock"),
		"ODEA_URL=" + c.baseURL,
		"ODEA_NO_UPDATE=1",
		"ODEA_NO_SYSTEMCTL=1",
		"ODEA_NO_DOCKER=1",
		"ODEA_NO_STARTUP=1",
		"ODEA_BROWSER=none",
		// Nothing leaves the runner: loopback is never proxied, the rest dies.
		"HTTPS_PROXY=http://127.0.0.1:9",
		"HTTP_PROXY=http://127.0.0.1:9",
	}
	daemon.Stdout = logFile
	daemon.Stderr = logFile
	if err := daemon.Start(); err != nil {
		t.Fatalf("start the connector: %v", err)
	}
	t.Cleanup(func() {
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
		_ = logFile.Close()
		// The turns of the fake tool are kept beside the connector log.
		if turns, err := os.ReadFile(filepath.Join(home, "fake-vibe", "turns.log")); err == nil {
			if keep := os.Getenv("ODEA_E2E_TOOL_TURNS_LOG"); keep != "" {
				_ = os.WriteFile(keep, turns, 0o600)
			}
		}
	})
	journal := func() string {
		raw, _ := os.ReadFile(logPath)
		return string(raw)
	}

	// The connector declares the tool.
	var machineID int64
	var sessions []e2eSession
	readMachine := func() bool {
		r := c.do(t, http.MethodGet, "/api/v3/machines", c.authOperator(t))
		r.RequireStatus(t, http.StatusOK)
		sessions = nil
		for _, raw := range extractListField(t, r.JSONMap(t), "machines") {
			m, ok := raw.(map[string]any)
			if !ok || m["machine"] != machine {
				continue
			}
			machineID = mustInt64(t, m, "id")
			for _, s := range extractListField(t, m, "sessions") {
				sm := s.(map[string]any)
				if role, _ := sm["role"].(string); role == e2eRole {
					sessions = append(sessions, e2eSession{id: mustInt64(t, sm, "session_id"), code: mustString(t, sm, "code")})
				}
			}
			for _, i := range extractListField(t, m, "installations") {
				im := i.(map[string]any)
				if tool, _ := im["tool"].(string); tool == "vibe" && im["credential_missing"] != true {
					return true
				}
			}
		}
		return false
	}
	waitFor(t, "the connector to declare vibe", readMachine)

	// The owner approves the tool, the root and the repository.
	for _, choice := range [][2]string{{"tool", "vibe"}, {"root", root}, {"repository", repo}} {
		c.do(t, http.MethodPost, "/api/v3/ui/machines/choices", c.authOperator(t),
			withJSON(t, map[string]any{"machine_id": machineID, "kind": choice[0], "key": choice[1], "state": "confirmed"}),
		).RequireStatus(t, http.StatusOK)
	}
	applied := regexp.MustCompile(`owner choices applied .*: 1 tool\(s\), 1 root\(s\), \d+ account\(s\), 1 project\(s\)`)
	waitFor(t, "the connector to apply the owner's choices", func() bool { return applied.MatchString(journal()) })

	// Launch a session, in a new thread.
	launched := c.do(t, http.MethodPost, "/api/v3/ui/sessions/launch", c.authOperator(t),
		withJSON(t, map[string]any{
			"new_thread": map[string]any{"subject": uniqueName("End-to-end tool thread")},
			"machine":    machine,
			"tool":       "vibe",
			"model":      e2eModel,
			"folder":     repo,
			"role":       e2eRole,
			"brief":      "Wait for the instructions written in this thread.",
		}))
	launched.RequireStatus(t, http.StatusCreated)
	threadID := mustInt64(t, launched.JSONMap(t), "thread_id")

	firstTurns := func() int { return strings.Count(journal(), "first turn completed") }
	waitFor(t, "the launched session to be declared and to end its first turn", func() bool {
		return readMachine() && len(sessions) == 1 && firstTurns() == 1
	})
	first := sessions[0]

	// message returns the id and the author's session code of the thread message
	// whose content holds text.
	message := func(text string) (int64, string, bool) {
		r := c.do(t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", threadID), c.authOperator(t))
		r.RequireStatus(t, http.StatusOK)
		for _, raw := range extractListField(t, r.JSONMap(t), "items") {
			m := raw.(map[string]any)
			content, _ := m["content"].(string)
			if !strings.Contains(content, text) {
				continue
			}
			code := ""
			if author, ok := m["author"].(map[string]any); ok {
				code, _ = author["session_code"].(string)
			}
			return mustInt64(t, m, "id"), code, true
		}
		return 0, "", false
	}
	say := func(content string) {
		r := c.do(t, http.MethodPost, "/api/v3/ui/message", c.authOperator(t),
			withJSON(t, map[string]any{"thread_id": threadID, "content": content}))
		if r.Status != http.StatusOK && r.Status != http.StatusCreated {
			t.Fatalf("POST /api/v3/ui/message: status=%d body=%s", r.Status, string(r.Body))
		}
	}
	expectReply := func(word string, from e2eSession) {
		t.Helper()
		var code string
		waitFor(t, "the tool to write reply:"+word, func() bool {
			var found bool
			_, code, found = message("reply:" + word)
			return found
		})
		if code != from.code {
			t.Fatalf("reply:%s written by session %q, want %q", word, code, from.code)
		}
	}

	// A message wakes the session, which writes in the thread.
	say(fmt.Sprintf("Please answer. E2E-DO:write:%d:woken", threadID))
	expectReply("woken", first)

	// The session asks a question, the human answers the card, and the answer
	// reaches the session.
	say(fmt.Sprintf("Please ask. E2E-DO:ask:%d:card", threadID))
	var cardID int64
	waitFor(t, "the question of the tool", func() bool {
		var found bool
		cardID, _, found = message("needs one choice (card)")
		return found
	})
	answered := c.do(t, http.MethodPost, "/api/v3/ui/answer", c.authOperator(t),
		withJSON(t, map[string]any{
			"thread_id":  threadID,
			"request_id": cardID,
			"choice":     1,
			"body":       fmt.Sprintf("Keep going. E2E-DO:write:%d:answered", threadID),
		}))
	if answered.Status != http.StatusOK && answered.Status != http.StatusCreated {
		t.Fatalf("POST /api/v3/ui/answer: status=%d body=%s", answered.Status, string(answered.Body))
	}
	expectReply("answered", first)

	// Hand off: the session writes its note, a second one takes the thread over.
	c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/ui/sessions/%d/handoffs", first.id), c.authOperator(t),
		withJSON(t, map[string]any{"reason": "end-to-end scenario", "tool": "vibe", "model": e2eModel}),
	).RequireStatus(t, http.StatusCreated)
	waitFor(t, "the successor to replace the session", func() bool {
		return readMachine() && len(sessions) == 1 && sessions[0].id != first.id && firstTurns() == 2
	})
	successor := sessions[0]
	say(fmt.Sprintf("Still there? E2E-DO:write:%d:relayed", threadID))
	expectReply("relayed", successor)

	// End the session.
	ended := c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/ui/sessions/%d/terminate", successor.id), c.authOperator(t),
		withJSON(t, map[string]any{"reason": "end-to-end scenario done"}))
	if ended.Status < 200 || ended.Status > 299 {
		t.Fatalf("terminate: status=%d body=%s", ended.Status, string(ended.Body))
	}
	waitFor(t, "the session to be ended", func() bool { return readMachine() && len(sessions) == 0 })
}
