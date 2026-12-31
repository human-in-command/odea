package claude

// Two credential worlds: the CLI's `~/.claude/.credentials.json`, and the Desktop application's own, never read (a Desktop login does not repair the CLI).
// `daemon-auth-status.json` is NOT reset by a successful login (measured): it only counts while the credentials are not rewritten since.
// Assumed, untested: a rewrite after `since` means a login.

import (
	"encoding/json"
	"os"
	"time"

	"odea/connector/internal/machine"
)

const DaemonStatus = "~/.claude/daemon-auth-status.json"

const ReconnectionReason = "reconnection needed (claude login)"

func ReconnectionRequired(status, credentials []byte, credentialsModTime time.Time) bool {
	if credentials != nil && !tokenPresent(credentials) {
		return true // file there, without a token: logged out
	}
	var s struct {
		Status string `json:"status"`
		Since  int64  `json:"since"`
	}
	if status == nil || json.Unmarshal(status, &s) != nil || s.Status != "auth_required" {
		return false
	}
	if credentials == nil {
		return true
	}
	return s.Since <= 0 || !credentialsModTime.After(time.UnixMilli(s.Since))
}

func tokenPresent(credentials []byte) bool {
	var f struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
		} `json:"claudeAiOauth"`
	}
	return json.Unmarshal(credentials, &f) == nil && f.ClaudeAiOauth.AccessToken != ""
}

// An unreadable file counts as absent: never a false alarm.
func LoginToRedo(credentialsPath, statusPath string) string {
	if credentialsPath == "" {
		credentialsPath = Credentials
	}
	if statusPath == "" {
		statusPath = DaemonStatus
	}
	ci, cs := machine.Expand(credentialsPath), machine.Expand(statusPath)
	var modTime time.Time
	ident, err := os.ReadFile(ci)
	if err != nil {
		ident = nil
	} else if st, e := os.Stat(ci); e == nil {
		modTime = st.ModTime()
	}
	status, err := os.ReadFile(cs)
	if err != nil {
		status = nil
	}
	if ReconnectionRequired(status, ident, modTime) {
		return ReconnectionReason
	}
	return ""
}
