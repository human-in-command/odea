package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var markerRe = regexp.MustCompile(`E2E-DO:(write|ask):([0-9]+):([a-z0-9-]+)`)

type fakeTurnConfig struct {
	prompt  string
	session string
	outDir  string
	resumed bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "--version":
			_, _ = fmt.Fprintln(stdout, "vibe 3.1.5")
			return 0
		case "--help":
			_, _ = fmt.Fprintln(stdout, "usage: vibe --prompt [TEXT] [--output MODE] [--output-dir DIR] [--model NAME] [--thinking LEVEL]")
			return 0
		}
	}

	cfg := parseArgs(args, stdin)
	if cfg.session == "" {
		cfg.session = newUUIDv4()
	}

	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = os.Getenv("HOME")
		if home == "" {
			home = os.Getenv("USERPROFILE")
		}
	}
	stateDir := filepath.Join(home, "fake-vibe")
	doneDir := filepath.Join(stateDir, "done")
	_ = os.MkdirAll(doneDir, 0o700)
	logPath := filepath.Join(stateDir, "turns.log")

	sessionID := os.Getenv("ODEA_SESSION_ID")
	if sessionID == "" {
		sessionID = "?"
	}
	resumedInt := 0
	if cfg.resumed {
		resumedInt = 1
	}
	appendLog(logPath, fmt.Sprintf("--- turn of session %s (vibe %s, resumed %d)\n%s\n",
		sessionID, cfg.session, resumedInt, cfg.prompt))

	matches := markerRe.FindAllStringSubmatch(cfg.prompt, -1)
	for _, m := range matches {
		verb, thread, word := m[1], m[2], m[3]
		if !markOnce(doneDir, verb+"-"+thread+"-"+word) {
			continue
		}
		switch verb {
		case "write":
			out := runOdea("reply:"+word, "write", thread)
			appendLog(logPath, out)
		case "ask":
			question := fmt.Sprintf("The end-to-end scenario needs one choice (%s): keep going or stop. Keeping going runs its last steps; stopping ends the test. Nothing else changes.\n", word)
			askArgs := []string{"ask", thread, "--option", "A - keep going", "--option", "B - stop here", "--recommend", "1"}
			out := runOdea(question, askArgs...)
			appendLog(logPath, out+"\n")
			if strings.Contains(out, "self_contained_confirmation_required") {
				confirmArgs := append(append([]string{}, askArgs...), "--confirm")
				appendLog(logPath, runOdea(question, confirmArgs...))
			}
		}
	}

	handoffKey := "handoff-" + os.Getenv("ODEA_SESSION_ID")
	if os.Getenv("ODEA_SESSION_ID") == "" {
		handoffKey = "handoff-0"
	}
	if cfg.resumed && strings.Contains(cfg.prompt, "Handoff requested by") && markOnce(doneDir, handoffKey) {
		note := "## My role and posture\nDeveloper of the end-to-end scenario: I answer the markers written in my thread.\n\n## Current state\nThe write and the question are done. The relay takes the thread over.\n\n## Next action\nWait for the next message of the thread.\n"
		appendLog(logPath, runOdea(note, "handoff-note"))
	}

	if cfg.outDir != "" {
		_ = os.MkdirAll(cfg.outDir, 0o700)
		exportDoc := map[string]any{
			"outcome":    "finished",
			"session_id": cfg.session,
			"steps":      1,
			"usage": map[string]int{
				"input_tokens":  10,
				"output_tokens": 5,
				"total_tokens":  15,
			},
			"config": map[string]string{
				"active_model": "e2e-model",
			},
		}
		if raw, mErr := json.Marshal(exportDoc); mErr == nil {
			_ = os.WriteFile(filepath.Join(cfg.outDir, "export.json"), append(raw, '\n'), 0o600)
		}
	}

	reply, _ := json.Marshal(map[string]string{
		"role":       "assistant",
		"content":    "done",
		"message_id": fmt.Sprintf("%s-%d", cfg.session, os.Getpid()),
	})
	_, _ = fmt.Fprintln(stdout, string(reply))
	_ = stderr
	return 0
}

func parseArgs(args []string, stdin io.Reader) fakeTurnConfig {
	var cfg fakeTurnConfig
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--prompt":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				data, _ := io.ReadAll(stdin)
				cfg.prompt = string(data)
			} else {
				cfg.prompt = args[i+1]
				i++
			}
		case "--resume":
			if i+1 < len(args) {
				cfg.session = args[i+1]
				i++
			}
			cfg.resumed = true
		case "--output-dir":
			if i+1 < len(args) {
				cfg.outDir = args[i+1]
				i++
			}
		case "--output", "--workdir", "--model", "--thinking", "--max-price":
			if i+1 < len(args) {
				i++
			}
		}
	}
	return cfg
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func markOnce(doneDir, key string) bool {
	path := filepath.Join(doneDir, key)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func appendLog(path, text string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(text)
	_ = f.Close()
}

func runOdea(stdinText string, args ...string) string {
	cmd := exec.Command("odea", args...)
	cmd.Stdin = bytes.NewBufferString(stdinText)
	out, _ := cmd.CombinedOutput()
	return string(out)
}
