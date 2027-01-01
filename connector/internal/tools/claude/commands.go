package claude

import (
	"encoding/json"
	"os"
	"strings"
)

// The working directory is the process's, not the line's.
func ResumeCommand(binary, key, text, mode string) []string {
	return []string{binary, "--resume", key, "-p", text, "--permission-mode", mode, "--output-format", "json"}
}

// `--bg --resume` (CLI 2.1.292) continues the session in the background under the same ID. Never `--remote-control`: the stopped job is removed first, and its saved options are not taken over.
// The text is the last argument, never a dash-led one (resumeHeader). The removed job keeps none of its isolation: without `--settings` the resume loses the right to write.
func BgResumeCommand(binary, key, mode, name, model, effort, isolation, promptCacheTTL string, text string) []string {
	cmd := []string{binary, "--bg", "--resume", key, "--permission-mode", mode, "-n", name}
	if model != "" {
		cmd = append(cmd, "--model", model)
	}
	if effort != "" {
		cmd = append(cmd, "--effort", effort)
	}
	cmd = append(cmd, LaunchSettings(isolation, promptCacheTTL)...)
	return append(cmd, text)
}

func ResumeText(msgFiles []string) (string, []string) {
	var b strings.Builder
	b.WriteString(resumeHeader)
	var taken []string
	for _, f := range msgFiles {
		body, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var env struct {
			Content string `json:"content"`
		}
		if json.Unmarshal(body, &env) != nil || env.Content == "" {
			continue
		}
		chunk := "\n\n" + env.Content
		if len(taken) > 0 && b.Len()+len(chunk) > promptMax {
			break
		}
		b.WriteString(chunk)
		taken = append(taken, f)
	}
	return b.String(), taken
}

// A missing or unreadable output is not a success: the messages are retried after the failure pause.
func TurnSucceeded(output []byte) bool {
	s := strings.TrimSpace(string(output))
	if i := strings.IndexByte(s, '{'); i > 0 {
		s = s[i:]
	}
	var r struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
	}
	if json.Unmarshal([]byte(s), &r) != nil {
		return false
	}
	return r.Type == "result" && r.Subtype == "success"
}
