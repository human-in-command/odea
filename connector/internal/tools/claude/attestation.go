// Claude Code delivers a peer message into a bypassPermissions session only if the sender attests its mode class (`from-mode`);
// otherwise it is held and a background session never sees it. The hook shim may not see the mode (a --bg session from a daemon spare),
// so the connector attests the transcript's permission-mode, else its spawn's mode (`mode_vu`, never the resume default).
package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"odea/connector/internal/contract"
)

// Without attestation, a message is held by Claude Code for approval and never shown to a background
// session (observed): it must not be counted as dropped.
var errUnknownMode = contract.NewFailure("unknown permission mode: without attestation, " +
	"Claude Code holds the message for approval instead of delivering it — deposit refused")

// The channel took the write but the conversation never showed the message: it is held for approval.
// Like errUnknownMode, no resume wait: the session is alive, and no turn will take the message.
type confirmationError struct{ marker string }

func (e *confirmationError) Error() string {
	return fmt.Sprintf("delivery unconfirmed: %q does not appear in transcript "+
		"(held or refused by session)", e.marker)
}

// Local mirror of delivery.ModeClass: the core does not import the tools.
func modeClass(mode string) string {
	if mode == "bypassPermissions" {
		return "bypass"
	}
	for _, p := range Permissions {
		if p == mode {
			return "prompting"
		}
	}
	return ""
}

// Freshest source: Claude Code writes a `permission-mode` line on each turn, resumes included.
func TranscriptMode(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimRight(lines[i], "\r")
		if !strings.Contains(l, `"permission-mode"`) {
			continue
		}
		var d transcriptLine
		if json.Unmarshal([]byte(l), &d) != nil {
			continue
		}
		if d.Type != "permission-mode" {
			continue
		}
		if m := string(d.PermissionMode); m != "" {
			return m, true
		}
	}
	return "", false
}

func (c *Claude) transcriptPath(key string) string {
	if foundSet := c.transcriptPaths(key); len(foundSet) > 0 {
		return foundSet[0]
	}
	return ""
}

// The same key may live under several project folders (a conversation resumed from another directory),
// and the delivery proof may land in any of them.
func (c *Claude) transcriptPaths(key string) []string {
	if key == "" {
		return nil
	}
	foundSet, _ := filepath.Glob(filepath.Join(escapedGlob(c.root, c.machine.Name()),
		"projects", "*", escapedGlob(key, c.machine.Name())+".jsonl"))
	sort.Strings(foundSet)
	return foundSet
}

func (c *Claude) knownMode(key string) string {
	if path := c.transcriptPath(key); path != "" {
		for _, end := range endTranscript {
			text, err := endOfFile(path, end)
			if err != nil {
				break
			}
			if m, ok := TranscriptMode(text); ok {
				return modeClass(m)
			}
			if st, err := os.Stat(path); err != nil || st.Size() <= end {
				break
			}
		}
	}
	if r := c.launchedByKey(key); r != nil && r.SeenMode {
		return modeClass(r.Mode)
	}
	return ""
}
