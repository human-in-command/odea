package sessionsecrets

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"time"
)

const fileVersion = 1

// The file is left as it is, and its content is never quoted in an error.
var ErrUnreadable = errors.New("sessionsecrets: the secrets file is unreadable")

var ErrUnwritable = errors.New("sessionsecrets: the secrets file cannot be written")

type entryJSON struct {
	Tool     string    `json:"tool"`
	Key      string    `json:"key"`
	Current  string    `json:"current,omitempty"`
	Pending  string    `json:"pending,omitempty"`
	Proof    string    `json:"proof,omitempty"`
	Session  int64     `json:"session,omitempty"`
	Ended    int64     `json:"ended,omitempty"`
	LastUsed time.Time `json:"last_used"`
}

type fileJSON struct {
	Version int         `json:"version"`
	Entries []entryJSON `json:"entries"`
}

func load(path string) ([]entryJSON, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrUnreadable
	}
	var f fileJSON
	if err := json.Unmarshal(raw, &f); err != nil || f.Version != fileVersion {
		return nil, ErrUnreadable
	}
	return f.Entries, nil
}

// Replaced atomically, so a reader sees the old or the new file; mode 0600 keeps other system users out.
func save(path string, entries []entryJSON, write func(string, []byte, os.FileMode) error) error {
	if entries == nil {
		entries = []entryJSON{}
	}
	raw, err := json.Marshal(fileJSON{Version: fileVersion, Entries: entries})
	if err != nil {
		return ErrUnwritable
	}
	if err := write(path, raw, 0o600); err != nil {
		return ErrUnwritable
	}
	return nil
}
