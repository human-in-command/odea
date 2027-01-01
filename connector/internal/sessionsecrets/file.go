package sessionsecrets

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"time"
)

const fileVersion = 1

// ErrUnreadable: the file exists but cannot be used. The file is left as it
// is; its content is never quoted.
var ErrUnreadable = errors.New("sessionsecrets: the secrets file is unreadable")

// ErrUnwritable: the file could not be written.
var ErrUnwritable = errors.New("sessionsecrets: the secrets file cannot be written")

// entryJSON is one entry as written on disk.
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

// load reads the file. A missing file is an empty store.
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

// save writes the whole file atomically with mode 0600.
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
