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

type benchRow struct{ point, result, detail string }

func TestE2ECodeBench(t *testing.T) {
	if os.Getenv("ODEA_E2E_CODE_BENCH") != "1" {
		t.Skip("run through run-code-bench.sh")
	}
	c := newContractClient(t)
	connBin := os.Getenv("ODEA_E2E_CONNECTOR_BIN")
	fakes := os.Getenv("ODEA_E2E_FAKES")

	home, err := os.MkdirTemp("", "odea-bench-")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "work")
	repo := filepath.Join(root, "demo")
	binDir := filepath.Join(home, "bin")
	odeaDir := filepath.Join(home, ".odea")
	state := filepath.Join(home, "fake-agent")
	for _, dir := range []string{repo, binDir, odeaDir, state, filepath.Join(home, ".vibe"), filepath.Join(home, ".grok")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(connBin, filepath.Join(binDir, "odea")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "--quiet", "--allow-empty", "-m", "init"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".vibe", ".env"), "MISTRAL_API_KEY=placeholder\n")
	write(filepath.Join(home, ".grok", "config.toml"), "[features]\ntelemetry = false\n[telemetry]\ntrace_upload = false\n"+
		"[cli]\nauto_update = false\n[harness]\ndisable_workspace_teleport = true\n[diagnostics]\nerror_reporting = false\n")

	write(filepath.Join(home, ".grok", "auth.json"), `{"access_token":"placeholder","user_id":"trial"}`)

	machine := uniqueName("bench")
	enrolled := c.do(t, http.MethodPost, "/api/v3/enroll", authNone(),
		withJSON(t, map[string]any{"machine": machine, "account": c.adminLogin}))
	enrolled.RequireStatus(t, http.StatusCreated)
	c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/admin/enrollments/%s/approve", mustString(t, enrolled.JSONMap(t), "user_code")),
		c.authOperator(t), withJSON(t, map[string]any{})).RequireStatus(t, http.StatusOK)
	granted := c.do(t, http.MethodPost, "/api/v3/enroll/token", authNone(),
		withJSON(t, map[string]any{"device_code": mustString(t, enrolled.JSONMap(t), "device_code")}))
	granted.RequireStatus(t, http.StatusOK)
	tokenPath := filepath.Join(odeaDir, "token")
	write(tokenPath, mustString(t, granted.JSONMap(t), "token")+"\n")
	config, err := json.Marshal(map[string]any{
		"url":        c.baseURL,
		"token_file": tokenPath,
		"discovery":  map[string]any{"roots": []string{root}},
		"tools": map[string]any{
			"vibe": map[string]any{"binary": filepath.Join(fakes, "vibe"), "models": []string{"e2e-model"}},
			"grok": map[string]any{"binary": filepath.Join(fakes, "grok"), "models": []string{"grok-e2e"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(odeaDir, "config.json")
	write(configPath, string(config))

	logPath := os.Getenv("ODEA_E2E_TOOL_CONNECTOR_LOG")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	daemon := exec.Command(connBin, "connector", "--config", configPath)
	daemon.Env = []string{
		"HOME=" + home, "PATH=" + binDir + ":/usr/bin:/bin",
		"ODEA_SOCKET=" + filepath.Join(home, "s.sock"), "ODEA_URL=" + c.baseURL,
		"ODEA_NO_UPDATE=1", "ODEA_NO_SYSTEMCTL=1", "ODEA_NO_DOCKER=1", "ODEA_NO_STARTUP=1", "ODEA_BROWSER=none",
		"HTTPS_PROXY=http://127.0.0.1:9", "HTTP_PROXY=http://127.0.0.1:9",
	}
	daemon.Stdout, daemon.Stderr = logFile, logFile
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	turnsPath := filepath.Join(state, "turns.log")
	turns := func() string {
		raw, _ := os.ReadFile(turnsPath)
		return string(raw)
	}
	var rows []benchRow
	t.Cleanup(func() {
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
		_ = logFile.Close()
		write(os.Getenv("ODEA_E2E_TOOL_TURNS_LOG"), turns())
		table := "| Point | Result | Detail |\n|---|---|---|\n"
		for _, r := range rows {
			table += fmt.Sprintf("| %s | %s | %s |\n", r.point, r.result, strings.NewReplacer("|", "/", "\n", " ").Replace(r.detail))
		}
		fmt.Println("BENCH TABLE\n" + table)
		if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
			write(summary, table)
		}
	})
	check := func(point string, possible bool, run func(t *testing.T) string) bool {
		if !possible {
			rows = append(rows, benchRow{point, "not tried", "an earlier step failed"})
			return false
		}
		detail, done := "see the test log", false
		t.Run(point, func(t *testing.T) {
			detail = run(t)
			done = true
		})
		result := "passes"
		if !done {
			result = "FAILS"
		}
		rows = append(rows, benchRow{point, result, detail})
		return done
	}
	await := func(t *testing.T, what string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(90 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatalf("still waiting for %s", what)
			}
			time.Sleep(statePeriod)
		}
	}

	var machineID int64
	var sessions []e2eSession
	var seen string
	readMachine := func(t *testing.T) bool {
		r := c.do(t, http.MethodGet, "/api/v3/machines", c.authOperator(t))
		r.RequireStatus(t, http.StatusOK)
		sessions = nil
		installed := map[string]bool{}
		seen = ""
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
				tool, _ := im["tool"].(string)
				if tool == "vibe" || tool == "grok" {
					seen += fmt.Sprintf("%s(credential_missing=%v) ", tool, im["credential_missing"])
					if im["credential_missing"] != true {
						installed[tool] = true
					}
				}
			}
		}
		return len(installed) == 2
	}

	var first e2eSession
	var launchThread, witnessThread int64
	witness := c.declareSession(t, "claude-code", uniqueName("witness"), "demo", "witness")
	asWitness := c.authSession(witness.IDStr)

	launched := check("launch a vibe session", true, func(t *testing.T) string {
		t.Cleanup(func() { t.Logf("tools last seen on the machine: %s", seen) })
		await(t, "both fake tools to be declared", func() bool { return readMachine(t) })
		for _, choice := range [][2]string{{"tool", "vibe"}, {"tool", "grok"}, {"root", root}, {"repository", repo}} {
			c.do(t, http.MethodPost, "/api/v3/ui/machines/choices", c.authOperator(t),
				withJSON(t, map[string]any{"machine_id": machineID, "kind": choice[0], "key": choice[1], "state": "confirmed"}),
			).RequireStatus(t, http.StatusOK)
		}
		applied := regexp.MustCompile(`owner choices applied .*: 2 tool\(s\), 1 root\(s\), \d+ account\(s\), 1 project\(s\)`)
		await(t, "the connector to apply the choices", func() bool {
			raw, _ := os.ReadFile(logPath)
			return applied.Match(raw)
		})
		r := c.do(t, http.MethodPost, "/api/v3/ui/sessions/launch", c.authOperator(t), withJSON(t, map[string]any{
			"new_thread": map[string]any{"subject": "trial of the shared code"},
			"machine":    machine, "tool": "vibe", "model": "e2e-model", "folder": repo, "role": e2eRole,
			"brief": "Wait for the instructions written in your threads.",
		}))
		r.RequireStatus(t, http.StatusCreated)
		launchThread = mustInt64(t, r.JSONMap(t), "thread_id")
		await(t, "the first turn", func() bool {
			readMachine(t)
			return len(sessions) == 1 && strings.Contains(turns(), fmt.Sprintf("turn end sid=%d\n", sessions[0].id))
		})
		first = sessions[0]
		opened := c.do(t, http.MethodPost, "/api/v3/threads", asWitness, withJSON(t, map[string]any{
			"subject": "messages to the code", "participants": []string{"#" + first.code},
		}))
		opened.RequireStatus(t, http.StatusCreated)
		witnessThread = mustInt64(t, opened.JSONMap(t), "id")
		return fmt.Sprintf("session %d, code %s", first.id, first.code)
	})
	code := first.code

	send := func(t *testing.T, word string) {
		t.Helper()
		c.do(t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", witnessThread), asWitness).RequireStatus(t, http.StatusOK)
		r := c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/requests", witnessThread), asWitness,
			withJSON(t, map[string]any{
				"content":    fmt.Sprintf("E2E-DO:write:%d:%s", witnessThread, word),
				"recipients": []string{"#" + code},
			}))
		t.Logf("request %s to #%s: %d %s", word, code, r.Status, r.Body)
		r.RequireStatus(t, http.StatusCreated)
	}
	answered := func(t *testing.T, word string, allowed ...int64) string {
		t.Helper()
		line := regexp.MustCompile(`answered ` + word + ` sid=(\d+) tool=(\w+) via=(\w+) rc=(\d+)`)
		var got []string
		await(t, "an answer to "+word, func() bool {
			got = line.FindStringSubmatch(turns())
			return got != nil
		})
		if got[4] != "0" {
			t.Fatalf("odea write refused: %s", got[0])
		}
		by := ""
		await(t, "reply:"+word+" in the thread", func() bool {
			r := c.do(t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0&limit=200", witnessThread), asWitness)
			r.RequireStatus(t, http.StatusOK)
			for _, raw := range extractListField(t, r.JSONMap(t), "items") {
				m := raw.(map[string]any)
				if content, _ := m["content"].(string); strings.Contains(content, "reply:"+word) {
					if author, ok := m["author"].(map[string]any); ok {
						by, _ = author["session_code"].(string)
					}
					return true
				}
			}
			return false
		})
		if by != code {
			t.Fatalf("reply:%s signed %q, want %q", word, by, code)
		}
		for _, id := range allowed {
			if got[1] == fmt.Sprint(id) {
				return fmt.Sprintf("answered by session %s (%s), read from its %s, signed %s", got[1], got[2], got[3], by)
			}
		}
		t.Fatalf("answered by session %s, want one of %v", got[1], allowed)
		return ""
	}
	gate := func(name string) string { return filepath.Join(state, "gate-"+name) }

	handoff := func(label, tool, model string, from e2eSession, possible bool) (e2eSession, bool) {
		var next e2eSession
		earlier, _ := os.ReadFile(logPath)
		check(label+": request to the code before", possible, func(t *testing.T) string {
			send(t, label+"-before")
			return answered(t, label+"-before", from.id)
		})
		held := check(label+": handoff asked, old agent not yet done", possible, func(t *testing.T) string {
			write(gate("before-note"), "")
			write(gate("after-note"), "")
			r := c.do(t, http.MethodPost, fmt.Sprintf("/api/v3/ui/sessions/%d/handoffs", from.id), c.authOperator(t),
				withJSON(t, map[string]any{"reason": "trial", "tool": tool, "model": model}))
			t.Logf("handoff: %d %s", r.Status, r.Body)
			r.RequireStatus(t, http.StatusCreated)
			await(t, "the old agent to hold", func() bool {
				return strings.Contains(turns(), fmt.Sprintf("holding before-note sid=%d\n", from.id))
			})
			send(t, label+"-during-1")
			return "request accepted (201) before the note"
		})
		check(label+": request accepted after the note, old agent still running", held, func(t *testing.T) string {
			_ = os.Remove(gate("before-note"))
			await(t, "the note", func() bool {
				return strings.Contains(turns(), fmt.Sprintf("note sid=%d rc=0\n", from.id))
			})
			await(t, "the old agent to hold again", func() bool {
				return strings.Contains(turns(), fmt.Sprintf("holding after-note sid=%d\n", from.id))
			})
			time.Sleep(5 * time.Second)
			readMachine(t)
			seen := fmt.Sprintf("%v", sessions)
			send(t, label+"-during-2")
			return "201; sessions listed at send time: " + seen
		})
		_ = os.Remove(gate("before-note"))
		_ = os.Remove(gate("after-note"))
		replaced := check(label+": the successor takes over with the same code", held, func(t *testing.T) string {
			await(t, "the successor", func() bool {
				readMachine(t)
				return len(sessions) == 1 && sessions[0].id != from.id &&
					strings.Contains(turns(), fmt.Sprintf("turn end sid=%d\n", sessions[0].id))
			})
			next = sessions[0]
			if next.code != code {
				t.Fatalf("successor code %s, want %s", next.code, code)
			}
			if !strings.Contains(turns(), fmt.Sprintf("turn start sid=%d tool=%s", next.id, tool)) {
				t.Fatalf("successor %d does not run %s", next.id, tool)
			}
			return fmt.Sprintf("session %d -> %d (%s), code %s", from.id, next.id, tool, next.code)
		})
		check(label+": no command refused for lack of proof", replaced, func(t *testing.T) string {
			raw, _ := os.ReadFile(logPath)
			if found := regexp.MustCompile(`.*refused: session_proof_required.*`).FindString(string(raw[len(earlier):])); found != "" {
				t.Fatal(found)
			}
			return "none in the connector log"
		})
		check(label+": a command of the old session is refused", replaced, func(t *testing.T) string {
			time.Sleep(12 * time.Second)
			command := exec.Command(connBin, "whoami")
			command.Env = []string{
				"HOME=" + home, "PATH=" + binDir + ":/usr/bin:/bin", "ODEA_SOCKET=" + filepath.Join(home, "s.sock"),
				fmt.Sprintf("ODEA_SESSION_ID=%d", from.id), "ODEA_SESSION_CODE=" + code,
			}
			out, err := command.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "no longer open") {
				t.Fatalf("whoami of session %d: %v: %s", from.id, err, out)
			}
			return strings.TrimSpace(string(out))
		})
		check(label+": odea whoami in the successor shows the code", replaced, func(t *testing.T) string {
			found := regexp.MustCompile(fmt.Sprintf(`whoami sid=%d: .*`, next.id)).FindString(turns())
			if !strings.Contains(found, code) {
				t.Fatalf("whoami: %q", found)
			}
			return "yes"
		})
		for _, n := range []string{"1", "2"} {
			check(label+": the request sent during ("+n+") is answered", held, func(t *testing.T) string {
				return answered(t, label+"-during-"+n, from.id, next.id)
			})
		}
		check(label+": request to the code after", replaced, func(t *testing.T) string {
			send(t, label+"-after")
			return answered(t, label+"-after", next.id)
		})
		check(label+": line written in the launch thread", replaced, func(t *testing.T) string {
			r := c.do(t, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages", launchThread), c.authOperator(t))
			r.RequireStatus(t, http.StatusOK)
			line := ""
			for _, raw := range extractListField(t, r.JSONMap(t), "items") {
				m := raw.(map[string]any)
				if content, _ := m["content"].(string); strings.Contains(content, code) {
					line = content
				}
				t.Logf("launch thread: %v", m["content"])
			}
			if len(line) > 200 {
				line = line[:200]
			}
			return "last line naming the code: " + line
		})
		return next, replaced
	}

	second, ok := handoff("vibe-to-vibe", "vibe", "e2e-model", first, launched)
	handoff("vibe-to-grok", "grok", "grok-e2e", second, ok)
}
