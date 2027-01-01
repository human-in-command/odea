// Package sessionsecrets keeps, on this machine, the secret of each session
// and the proof its terminals carry, in one file of the connector state
// folder. It makes no network call.
//
// The file is written with mode 0600, so it protects against other system
// users of the machine. It does not protect against other sessions of the
// same user, which can read the same file.
//
// Within one process every operation is serialized, so two simultaneous
// preparations of one key return the same pair. There is no lock between
// processes: only the connector service writes the file; other processes
// only read it, and a read sees either the old or the new file.
package sessionsecrets

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"odea/connector/internal/machine"
)

// RetentionDays: an entry unused for this long is removed by Purge, unless
// its session is open.
const RetentionDays = 90

const retention = RetentionDays * 24 * time.Hour

// Config: where the file is and what the store reads from outside, so that
// tests need neither the real folder, the real clock nor real randomness.
type Config struct {
	Path string           // the file, normally state.Paths.Secrets
	Now  func() time.Time // defaults to time.Now
	Rand io.Reader        // defaults to crypto/rand
}

// Pair is what a declaration sends: the secret already in force for the key
// (empty when none) and the one prepared for this declaration.
type Pair struct {
	Previous Secret
	Next     Secret
}

// Entry is a copy of what is kept for one conversation key of one tool.
type Entry struct {
	Tool     string
	Key      string
	Current  Secret
	Pending  Secret
	Proof    Secret
	Session  int64 // 0 until confirmed
	Ended    int64
	LastUsed time.Time
}

// Store is the secrets file of one machine.
type Store struct {
	cfg   Config
	mu    sync.Mutex
	write func(path string, body []byte, mode os.FileMode) error
}

func (s *Store) save(entries []entryJSON) error {
	return save(s.cfg.Path, entries, s.write)
}

// Open returns a store on cfg.Path. The file is not read until used.
func Open(cfg Config) *Store {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Store{cfg: cfg, write: machine.WriteAtomic}
}

// ErrNothingPrepared: Confirm or Abandon found no prepared secret for this key.
var ErrNothingPrepared = errors.New("sessionsecrets: nothing prepared for this key")

func find(es []entryJSON, tool, key string) int {
	for i := range es {
		if es[i].Tool == tool && es[i].Key == key {
			return i
		}
	}
	return -1
}

func toEntry(e entryJSON) Entry {
	return Entry{Tool: e.Tool, Key: e.Key, Current: Secret(e.Current), Pending: Secret(e.Pending),
		Proof: Secret(e.Proof), Session: e.Session, Ended: e.Ended, LastUsed: e.LastUsed}
}

// Prepare returns the pair to declare with. A secret prepared earlier and
// not yet confirmed or abandoned is returned unchanged, so a repeated
// declaration sends the same pair. A new pair is written to disk before it
// is returned. The terminal proof of the key is created with its entry.
func (s *Store) Prepare(tool, key string) (Pair, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil {
		return Pair{}, err
	}
	i := find(es, tool, key)
	if i >= 0 && es[i].Pending != "" {
		return Pair{Previous: Secret(es[i].Current), Next: Secret(es[i].Pending)}, nil
	}
	next, err := generate(s.cfg.Rand)
	if err != nil {
		return Pair{}, err
	}
	if i < 0 {
		es = append(es, entryJSON{Tool: tool, Key: key})
		i = len(es) - 1
	}
	if es[i].Proof == "" {
		proof, err := generate(s.cfg.Rand)
		if err != nil {
			return Pair{}, err
		}
		es[i].Proof = proof.Reveal()
	}
	es[i].Pending = next.Reveal()
	es[i].LastUsed = s.cfg.Now().UTC()
	if err := s.save(es); err != nil {
		return Pair{}, err
	}
	return Pair{Previous: Secret(es[i].Current), Next: next}, nil
}

// Confirm makes the prepared secret the current one, for this session (the
// server adopted it).
func (s *Store) Confirm(tool, key string, session int64) error {
	return s.settle(tool, key, func(e *entryJSON) {
		e.Current, e.Pending, e.Session = e.Pending, "", session
	})
}

// Abandon drops the prepared secret and keeps the current one (the server
// kept the previous secret, or does not protect sessions). A non-zero
// session number is recorded.
func (s *Store) Abandon(tool, key string, session int64) error {
	return s.settle(tool, key, func(e *entryJSON) {
		e.Pending = ""
		if session != 0 {
			e.Session = session
		}
	})
}

func (s *Store) settle(tool, key string, apply func(*entryJSON)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil {
		return err
	}
	i := find(es, tool, key)
	if i < 0 || es[i].Pending == "" {
		return ErrNothingPrepared
	}
	apply(&es[i])
	es[i].Ended = 0
	es[i].LastUsed = s.cfg.Now().UTC()
	return s.save(es)
}

func (s *Store) MarkEnded(tool, key string, session int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := load(s.cfg.Path)
	if err != nil {
		return err
	}
	index := find(entries, tool, key)
	if index < 0 || entries[index].Session == 0 || (session != 0 && entries[index].Session != session) {
		return nil
	}
	entries[index].Ended = entries[index].Session
	entries[index].LastUsed = s.cfg.Now().UTC()
	return s.save(entries)
}

func (s *Store) Claim(tool, key string, session int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := load(s.cfg.Path)
	if err != nil || session == 0 {
		return err
	}
	released := false
	for i := range entries {
		if entries[i].Session == session && (entries[i].Tool != tool || entries[i].Key != key) {
			entries[i].Session, released = 0, true
		}
	}
	if !released {
		return nil
	}
	return s.save(entries)
}

// ByKey returns a copy of the entry for a conversation key.
func (s *Store) ByKey(tool, key string) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil {
		return Entry{}, false, err
	}
	if i := find(es, tool, key); i >= 0 {
		return toEntry(es[i]), true, nil
	}
	return Entry{}, false, nil
}

// BySession returns a copy of the entry confirmed for a session number.
func (s *Store) BySession(session int64) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil || session == 0 {
		return Entry{}, false, err
	}
	for _, e := range es {
		if e.Session == session {
			return toEntry(e), true, nil
		}
	}
	return Entry{}, false, nil
}

func (s *Store) Proof(tool, key string, session int64) (Secret, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil {
		return "", false, err
	}
	if tool != "" && key != "" {
		if i := find(es, tool, key); i >= 0 && es[i].Proof != "" {
			return Secret(es[i].Proof), true, nil
		}
	}
	if session > 0 {
		for _, e := range es {
			if e.Session == session && e.Proof != "" {
				return Secret(e.Proof), true, nil
			}
		}
	}
	return "", false, nil
}

func (s *Store) Touch(session int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil || session == 0 {
		return err
	}
	for i := range es {
		if es[i].Session == session {
			es[i].LastUsed = s.cfg.Now().UTC()
			return s.save(es)
		}
	}
	return nil
}

// Purge removes the entries unused for RetentionDays or more, except those
// whose session open reports as open. It returns how many were removed.
func (s *Store) Purge(open func(session int64) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	es, err := load(s.cfg.Path)
	if err != nil {
		return 0, err
	}
	cutoff := s.cfg.Now().Add(-retention)
	kept := make([]entryJSON, 0, len(es))
	for _, e := range es {
		stale := !e.LastUsed.After(cutoff)
		isOpen := e.Session != 0 && open != nil && open(e.Session)
		if stale && !isOpen {
			continue
		}
		kept = append(kept, e)
	}
	removed := len(es) - len(kept)
	if removed == 0 {
		return 0, nil
	}
	return removed, s.save(kept)
}
