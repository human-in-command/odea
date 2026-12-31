package cursor

// The conversation's session_id (used for `--resume`) comes from the turn's JSON result, which is authoritative,
// or from the sessionStart hook, which the 2026.10.01 CLI fires in `-p` (a per-job file, read back).
// The first noted wins: a cursor-agent started INSIDE the turn inherits the job.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

var jobRe = regexp.MustCompile(`^cursor-[0-9]{1,20}-[0-9]{1,10}$`)

func CursorAttachments() string {
	return filepath.Join(machine.Expand(state.StateDir()), "cursor-agent-lancements")
}

func noteAttachment(folder, job, conv string) (bool, error) {
	if !jobRe.MatchString(job) || !ConversationRe.MatchString(conv) {
		return false, errors.New("unreadable job or conversation")
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(filepath.Join(folder, job), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(conv + "\n")
	if e := f.Close(); err == nil {
		err = e
	}
	return err == nil, err
}

func readAttachment(folder, job string) string {
	if folder == "" || !jobRe.MatchString(job) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(folder, job))
	if err != nil {
		return ""
	}
	if c := strings.TrimSpace(string(b)); ConversationRe.MatchString(c) {
		return c
	}
	return ""
}

func forgetAttachment(folder, job string) {
	if folder != "" && jobRe.MatchString(job) {
		_ = os.Remove(filepath.Join(folder, job))
	}
}
