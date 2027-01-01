package contract_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	dayMachine = "stall-host"
	daySettle  = 5 * time.Second
	dayWait    = 150 * time.Second
)

type day struct {
	t        *testing.T
	client   *contractClient
	home     string
	repo     string
	journal  []string
	sessions map[string]int64
	codes    []string
	address  map[string]string
	steps    int
}

func TestStructureDay(t *testing.T) {
	output := os.Getenv("ODEA_DAY_JOURNAL")
	if output == "" {
		t.Skip("run through run-structure-day.sh")
	}
	d := &day{t: t, client: newContractClient(t), sessions: map[string]int64{}, address: map[string]string{}}
	d.startMachine()
	t.Cleanup(func() {
		d.collectAgentLogs()
		if err := os.WriteFile(output, []byte(strings.Join(d.journal, "\n")+"\n"), 0o600); err != nil {
			t.Errorf("write the journal: %v", err)
		}
	})
	d.play()
}

func (d *day) play() {
	t := d.t
	launched := d.operator(http.MethodPost, "/api/v3/sessions/launch", map[string]any{
		"new_thread": map[string]any{"subject": "Plant fair morning"},
		"machine":    dayMachine,
		"tool":       "vibe",
		"model":      e2eModel,
		"folder":     d.repo,
		"role":       "coordination",
		"brief":      "Wait for the instructions written in this thread.",
	}, http.StatusCreated)
	morning := mustInt64(t, launched.JSONMap(t), "thread_id")
	d.joined("coordination")
	if plan := os.Getenv("ODEA_DAY_PLAN"); plan != "" {
		d.poseStructure(plan)
	}

	for _, role := range []string{"welcome", "orders"} {
		d.run(morning, "coordination", "Wait for the instructions written in this thread.",
			"spawn", strconv.FormatInt(morning, 10), "--machine", dayMachine, "--tool", "vibe",
			"--model", e2eModel, "--folder", d.repo, "--role", role, "--because", "scripted scenario")
		d.joined(role)
	}
	thread := strconv.FormatInt(morning, 10)

	d.run(morning, "welcome", "Forty tomato plants are reserved for the morning.", "write", thread)
	d.run(morning, "orders", "", "threads")
	d.run(morning, "welcome", "Which crates go first?", "open", "Seed orders", "--goal", "Pack the orders of the fair",
		"--with", d.address["orders"])
	seeds := d.threadNamed("Seed orders")
	seed := strconv.FormatInt(seeds, 10)
	d.run(morning, "welcome", "", "invite", seed, d.address["coordination"], "--because", "the total must be checked")
	d.run(morning, "welcome", "", "rename", seed, "Seed orders of the fair")
	d.run(morning, "orders", "", "leave", seed, "my crates are packed", "--confirm")
	d.run(morning, "welcome", "", "invite", seed, d.address["orders"], "--because", "one crate is missing")
	d.run(morning, "welcome", "", "close", seed, "the crates are checked", "--confirm")
	d.run(morning, "welcome", "", "reopen", seed, "a late order arrived")
	d.run(morning, "orders", "", "wake", seed, "Check the late order.", "--in", "1m")
	d.waitFor("the wake-up to be delivered", func() bool {
		return strings.Count(d.agentLogs(), "Check the late order.") >= 3
	})
	d.settle()

	question := "The fair opens at nine and one crate of basil is still missing: sell without it or wait."
	d.run(morning, "coordination", question, "ask", thread, "--option", "A - sell without it",
		"--option", "B - wait", "--recommend", "1", "--confirm")
	d.answer(morning, "needs one crate", "one crate of basil")

	d.operator(http.MethodPost, fmt.Sprintf("/api/v3/ui/sessions/%d/handoffs", d.sessions["orders"]),
		map[string]any{"tool": "vibe", "model": e2eModel}, http.StatusCreated)
	former := d.sessions["orders"]
	d.waitFor("the successor of orders", func() bool {
		ids := d.liveSessions()["orders"]
		return len(ids) == 1 && ids[0] != former
	})
	d.joined("orders")
	d.run(morning, "orders", "The relay is in place.", "write", seed)
	d.run(morning, "orders", "", "whoami")

	d.operator(http.MethodPost, fmt.Sprintf("/api/v3/ui/sessions/%d/terminate", d.sessions["welcome"]),
		map[string]any{"reason": "the welcome desk closes"}, 0)
	d.waitFor("welcome to end", func() bool { return len(d.liveSessions()["welcome"]) == 0 })
	d.run(morning, "coordination", "The welcome desk is closed.", "write", thread)

	for id := int64(1); id <= 10; id++ {
		r := d.client.do(t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", id), d.client.authOperator(t))
		d.note("=== thread %d: %d %s", id, r.Status, string(r.Body))
	}
}

func (d *day) poseStructure(path string) {
	plan, err := os.ReadFile(path)
	if err != nil {
		d.t.Fatalf("read the plan: %v", err)
	}
	created := d.client.do(d.t, http.MethodPost, "/api/v3/ui/structures", d.client.authOperator(d.t),
		withJSON(d.t, map[string]any{"name": "plant-fair", "purpose": "Run the plant fair", "plan": json.RawMessage(plan)}))
	created.RequireStatus(d.t, http.StatusCreated)
	id := mustInt64(d.t, created.JSONMap(d.t), "id")
	validated := d.client.do(d.t, http.MethodPost, fmt.Sprintf("/api/v3/ui/structures/%d/versions/1/validate", id),
		d.client.authOperator(d.t), withJSON(d.t, map[string]any{"validated_version": 0}))
	validated.RequireStatus(d.t, http.StatusOK)
	projects := d.client.do(d.t, http.MethodGet, "/api/v3/projects", d.client.authOperator(d.t))
	projects.RequireStatus(d.t, http.StatusOK)
	listed := extractListField(d.t, projects.JSONMap(d.t), "items")
	if len(listed) != 1 {
		d.t.Fatalf("want the one repository of the day, got: %s", string(projects.Body))
	}
	installed := d.client.do(d.t, http.MethodPost, fmt.Sprintf("/api/v3/ui/structures/%d/crews", id), d.client.authOperator(d.t),
		withJSON(d.t, map[string]any{"name": "north-stall", "version": 1, "mode": "block",
			"repository_id": mustInt64(d.t, listed[0].(map[string]any), "id")}))
	if installed.Status >= 300 {
		d.t.Fatalf("install the crew: status=%d body=%s", installed.Status, string(installed.Body))
	}
	d.t.Logf("structure %d posed with a crew: %s", id, string(installed.Body))
	d.archiveWants(id, "archive", http.StatusConflict)
	copied := d.client.do(d.t, http.MethodPost, fmt.Sprintf("/api/v3/ui/structures/%d/duplicate", id), d.client.authOperator(d.t),
		withJSON(d.t, map[string]any{"name": "spare-fair"}))
	copied.RequireStatus(d.t, http.StatusCreated)
	spare := mustInt64(d.t, copied.JSONMap(d.t), "id")
	d.archiveWants(spare, "archive", http.StatusOK)
	d.archiveWants(spare, "restore", http.StatusOK)
}

func (d *day) archiveWants(id int64, gesture string, want int) {
	answer := d.client.do(d.t, http.MethodPost, fmt.Sprintf("/api/v3/ui/structures/%d/%s", id, gesture),
		d.client.authOperator(d.t), withJSON(d.t, map[string]any{"reason": "the fair is over"}))
	d.t.Logf("%s structure %d: %d %s", gesture, id, answer.Status, string(answer.Body))
	if answer.Status != want && (want >= 300 || answer.Status >= 300) {
		d.t.Fatalf("%s structure %d: status=%d want %d body=%s", gesture, id, answer.Status, want, string(answer.Body))
	}
}

func (d *day) run(thread int64, role, input string, args ...string) {
	d.steps++
	step := fmt.Sprintf("s%02d-%s-%s", d.steps, role, args[0])
	payload, err := json.Marshal(map[string]any{"args": args, "input": input})
	if err != nil {
		d.t.Fatalf("marshal the command: %v", err)
	}
	d.say(thread, fmt.Sprintf("Step %d. E2E-RUN:%d:%s:%s", d.steps, d.sessions[role], step,
		base64.StdEncoding.EncodeToString(payload)))
	d.waitFor(step, func() bool {
		_, err := os.Stat(filepath.Join(d.home, "fake-agent", "done", step))
		return err == nil
	})
	d.settle()
	logs := d.agentLogs()
	_, after, _ := strings.Cut(logs, "=== command "+step+":")
	lines := strings.SplitN(after, "\n", 3)
	if len(lines) < 2 || lines[1] != "exit 0" {
		shown := after
		if len(shown) > 600 {
			shown = shown[:600]
		}
		d.t.Errorf("%s: want exit 0, got:%s", step, shown)
	}
	d.note("--- %s done", step)
}

func (d *day) say(thread int64, content string) {
	r := d.client.do(d.t, http.MethodPost, "/api/v3/ui/message", d.client.authOperator(d.t),
		withJSON(d.t, map[string]any{"thread_id": thread, "content": content}))
	if r.Status != http.StatusOK && r.Status != http.StatusCreated {
		d.t.Fatalf("owner message: status=%d body=%s", r.Status, string(r.Body))
	}
}

func (d *day) answer(thread int64, what, marker string) {
	var question int64
	d.waitFor(what, func() bool {
		r := d.client.do(d.t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", thread), d.client.authOperator(d.t))
		r.RequireStatus(d.t, http.StatusOK)
		for _, raw := range extractListField(d.t, r.JSONMap(d.t), "items") {
			m := raw.(map[string]any)
			content, _ := m["content"].(string)
			if strings.Contains(content, marker) && !strings.Contains(content, "E2E-RUN") {
				question = mustInt64(d.t, m, "id")
				return true
			}
		}
		return false
	})
	d.operator(http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"thread_id": thread, "request_id": question, "choice": 1, "body": "Sell without it.",
	}, 0)
	d.settle()
}

func (d *day) operator(method, path string, body map[string]any, want int) *contractResponse {
	r := d.client.do(d.t, method, path, d.client.authOperator(d.t), withJSON(d.t, body))
	d.note("=== owner %s %s: %d", method, path, r.Status)
	if (want != 0 && r.Status != want) || r.Status >= 300 {
		d.t.Fatalf("%s %s: status=%d body=%s", method, path, r.Status, string(r.Body))
	}
	return r
}

func (d *day) note(format string, args ...any) {
	d.journal = append(d.journal, fmt.Sprintf(format, args...))
}

func (d *day) liveSessions() map[string][]int64 {
	r := d.client.do(d.t, http.MethodGet, "/api/v3/machines", d.client.authOperator(d.t))
	r.RequireStatus(d.t, http.StatusOK)
	live := map[string][]int64{}
	for _, raw := range extractListField(d.t, r.JSONMap(d.t), "machines") {
		m := raw.(map[string]any)
		if m["machine"] != dayMachine {
			continue
		}
		for _, s := range extractListField(d.t, m, "sessions") {
			session := s.(map[string]any)
			role, _ := session["role"].(string)
			live[role] = append(live[role], mustInt64(d.t, session, "session_id"))
			if code, _ := session["code"].(string); code != "" && !slices.Contains(d.codes, code) {
				d.codes = append(d.codes, code)
				d.note("=== code %s", code)
			}
		}
	}
	return live
}

func (d *day) joined(role string) {
	d.waitFor("the session "+role, func() bool {
		ids := d.liveSessions()[role]
		if len(ids) != 1 {
			return false
		}
		d.sessions[role] = ids[0]
		_, err := os.Stat(filepath.Join(d.home, "fake-agent", "done", fmt.Sprintf("whoami-%d", ids[0])))
		return err == nil
	})
	d.settle()
	raw, err := os.ReadFile(filepath.Join(d.home, "fake-agent", fmt.Sprintf("session-%d.log", d.sessions[role])))
	if err != nil {
		d.t.Fatalf("read the log of %s: %v", role, err)
	}
	found := regexp.MustCompile(`you are ([\w.-]+@[\w.-]+) \([^)]*\), session "(\w{5})"`).FindSubmatch(raw)
	if found == nil {
		d.t.Fatalf("no address in the first prompt of %s:\n%s", role, raw)
	}
	d.address[role] = string(found[1]) + "#" + string(found[2])
}

func (d *day) threadNamed(subject string) int64 {
	found := regexp.MustCompile(`#(\d+)\)`)
	_, after, ok := strings.Cut(d.agentLogs(), fmt.Sprintf("ok thread %q", subject))
	if !ok {
		d.t.Fatalf("no command opened %q", subject)
	}
	match := found.FindStringSubmatch(after)
	if match == nil {
		d.t.Fatalf("no thread number after opening %q: %.400s", subject, after)
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		d.t.Fatalf("thread number: %v", err)
	}
	return id
}

func (d *day) sessionLogs() []string {
	paths, err := filepath.Glob(filepath.Join(d.home, "fake-agent", "session-*.log"))
	if err != nil {
		d.t.Fatalf("list the agent logs: %v", err)
	}
	slices.Sort(paths)
	return paths
}

func (d *day) agentLogs() string {
	var all strings.Builder
	for _, path := range d.sessionLogs() {
		raw, _ := os.ReadFile(path)
		all.Write(raw)
	}
	return all.String()
}

func (d *day) collectAgentLogs() {
	for _, path := range d.sessionLogs() {
		raw, _ := os.ReadFile(path)
		d.note("=== agent %s\n%s", filepath.Base(path), raw)
	}
}

func (d *day) waitFor(what string, check func() bool) {
	d.t.Helper()
	deadline := time.Now().Add(dayWait)
	for !check() {
		if time.Now().After(deadline) {
			raw, _ := os.ReadFile(filepath.Join(d.home, "connector.log"))
			d.t.Fatalf("still waiting after %s for %s\nagents:\n%s\nconnector:\n%s", dayWait, what, d.agentLogs(), raw)
		}
		time.Sleep(statePeriod)
	}
}

func (d *day) settle() {
	last, since := "", time.Now()
	d.waitFor("the agents to go quiet", func() bool {
		if now := d.agentLogs(); now != last {
			last, since = now, time.Now()
		}
		return time.Since(since) >= daySettle
	})
}

func (d *day) startMachine() {
	t, c := d.t, d.client
	connBin := os.Getenv("ODEA_E2E_CONNECTOR_BIN")
	agent := os.Getenv("ODEA_E2E_FAKE_GESTURES")
	if connBin == "" || agent == "" {
		t.Fatalf("ODEA_E2E_CONNECTOR_BIN and ODEA_E2E_FAKE_GESTURES must be set")
	}
	home, err := os.MkdirTemp("", "odea-day-")
	if err != nil {
		t.Fatalf("create the isolated home: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	if home, err = filepath.EvalSymlinks(home); err != nil {
		t.Fatalf("resolve the isolated home: %v", err)
	}
	d.home = home
	root := filepath.Join(home, "work")
	d.repo = filepath.Join(root, "fair")
	binDir := filepath.Join(home, "bin")
	odeaDir := filepath.Join(home, ".odea")
	vibeDir := filepath.Join(home, ".vibe")
	for _, dir := range []string{d.repo, binDir, odeaDir, vibeDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	if err := os.Symlink(connBin, filepath.Join(binDir, "odea")); err != nil {
		t.Fatalf("put odea on the PATH: %v", err)
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"remote", "add", "origin", "https://example.com/plant/fair.git"},
		{"-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "--quiet", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", d.repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(vibeDir, ".env"), []byte("MISTRAL_API_KEY=placeholder\n"), 0o600); err != nil {
		t.Fatalf("write the key of the fake tool: %v", err)
	}

	enrolled := c.do(t, http.MethodPost, "/api/v3/enroll", authNone(),
		withJSON(t, map[string]any{"machine": dayMachine, "account": c.adminLogin}))
	enrolled.RequireStatus(t, http.StatusCreated)
	d.operator(http.MethodPost, fmt.Sprintf("/api/v3/admin/enrollments/%s/approve", mustString(t, enrolled.JSONMap(t), "user_code")),
		map[string]any{}, http.StatusOK)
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
		"tools":      map[string]any{"vibe": map[string]any{"binary": agent, "models": []string{e2eModel}}},
	})
	if err != nil {
		t.Fatalf("marshal the connector config: %v", err)
	}
	configPath := filepath.Join(odeaDir, "config.json")
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		t.Fatalf("write the connector config: %v", err)
	}
	logPath := filepath.Join(home, "connector.log")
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
	})

	var machineID int64
	d.waitFor("the connector to declare vibe", func() bool {
		r := c.do(t, http.MethodGet, "/api/v3/machines", c.authOperator(t))
		r.RequireStatus(t, http.StatusOK)
		for _, raw := range extractListField(t, r.JSONMap(t), "machines") {
			m := raw.(map[string]any)
			if m["machine"] != dayMachine {
				continue
			}
			machineID = mustInt64(t, m, "id")
			for _, i := range extractListField(t, m, "installations") {
				installation := i.(map[string]any)
				if installation["tool"] == "vibe" && installation["credential_missing"] != true {
					return true
				}
			}
		}
		return false
	})
	for _, choice := range [][2]string{{"tool", "vibe"}, {"root", root}, {"repository", d.repo}} {
		d.operator(http.MethodPost, "/api/v3/ui/machines/choices",
			map[string]any{"machine_id": machineID, "kind": choice[0], "key": choice[1], "state": "confirmed"}, http.StatusOK)
	}
	applied := regexp.MustCompile(`owner choices applied .*: 1 tool\(s\), 1 root\(s\), \d+ account\(s\), 1 project\(s\)`)
	d.waitFor("the connector to apply the owner's choices", func() bool {
		raw, _ := os.ReadFile(logPath)
		return applied.Match(raw)
	})
}
