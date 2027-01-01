package pi

// A message posted mid-turn is sent to Pi with the RPC command `steer`, delivered before its next model call.
// The relay holds Pi's stdin, so the turn survives a connector restart.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"odea/connector/internal/tools/turnspine"
	"path/filepath"
	"strings"
	"time"
)

// The turn's end takes a handed batch back sooner.
const steerConfirmWait = 30 * time.Minute

func promptLine(invite string) string {
	b, _ := json.Marshal(map[string]string{"id": "odea-prompt", "type": "prompt", "message": cleanPrompt(invite)})
	return string(b)
}

func steerLine(hand, text string) string {
	b, _ := json.Marshal(map[string]string{"id": "odea-steer-" + hand, "type": "steer", "message": text})
	return string(b)
}

// The book decides which markers count.
func markersIn(output string) []turnspine.HandSeen {
	var out []turnspine.HandSeen
	for _, line := range strings.Split(output, "\n") {
		if userMessageLine(line) {
			out = append(out, turnspine.MarkersIn(line)...)
		}
	}
	return out
}

func userMessageLine(line string) bool {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return false
	}
	var ev struct {
		Type    string `json:"type"`
		Message *struct {
			Role string `json:"role"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return false
	}
	return (ev.Type == "message_start" || ev.Type == "message_end") && ev.Message != nil && ev.Message.Role == "user"
}

func settledLine(line string) bool {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, `{`) || !strings.Contains(line, "agent_settled") {
		return false
	}
	var ev struct {
		Type string `json:"type"`
	}
	return json.Unmarshal([]byte(line), &ev) == nil && ev.Type == "agent_settled"
}

func rpcArgs(t Turn) []string {
	a := turnArgs(t)
	for i := 0; i+1 < len(a); i++ {
		if a[i] == "--mode" {
			a[i+1] = "rpc"
		}
	}
	return a
}

// The relay's file paths are filled in by the launch hook (fillRelayPaths): the unit names them only at launch.
const (
	phSocket  = "{relay-socket}"
	phErrors  = "{relay-errors}"
	phJournal = "{relay-journal}"
)

func relayArgv(self, firstLine string, engine []string) []string {
	argv := []string{self, "__relais-pi", "--socket", phSocket, "--erreurs", phErrors, "--journal", phJournal,
		"--first-line", firstLine, "--"}
	return append(argv, engine...)
}

func isRelayLaunch(argv []string) bool {
	for _, a := range argv {
		if a == "__relais-pi" {
			return true
		}
	}
	return false
}

// The socket gets a short hash name: a Unix socket address length is bounded.
func fillRelayPaths(argv []string, errs string) ([]string, string) {
	sum := sha256.Sum256([]byte(errs))
	socket := filepath.Join(filepath.Dir(errs), hex.EncodeToString(sum[:])[:16]+".sock")
	journal := strings.TrimSuffix(errs, ".err") + ".relais.log"
	out := make([]string, len(argv))
	for i, a := range argv {
		switch a {
		case phSocket:
			a = socket
		case phErrors:
			a = errs
		case phJournal:
			a = journal
		}
		out[i] = a
	}
	return out, socket
}

// No agent_settled comes after a refused prompt: the turn is over.
func promptRejected(line string) bool {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") || !strings.Contains(line, `"odea-prompt"`) {
		return false
	}
	var ev struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Success *bool  `json:"success"`
		Data    struct {
			Disposition string `json:"disposition"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil || ev.ID != "odea-prompt" || ev.Type != "response" {
		return false
	}
	return (ev.Success != nil && !*ev.Success) || ev.Data.Disposition == "handled"
}
