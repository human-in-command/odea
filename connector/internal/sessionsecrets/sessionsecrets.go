// The file is written with mode 0600: it protects against other system users, but not against other sessions of the same user.
// Operations are serialized within one process only: no lock exists between processes, so only the connector service writes the file.
// Other processes only read it, and a read sees either the old or the new file.
package sessionsecrets

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"odea/connector/internal/machine"
)

const RetentionDays = 90

const retention = RetentionDays * 24 * time.Hour

type Config struct {
	Path string
	Now  func() time.Time
	Rand io.Reader
}

type Pair struct {
	Previous Secret
	Next     Secret
}

type Entry struct {
	Tool     string
	Key      string
	Current  Secret
	Pending  Secret
	Proof    Secret
	Session  int64
	Ended    int64
	LastUsed time.Time
}

type Store struct {
	cfg   Config
	mu    sync.Mutex
	write func(path string, body []byte, mode os.FileMode) error
}

func (s *Store) save(entries []entryJSON) error {
	return save(s.cfg.Path, entries, s.write)
}

func Open(cfg Config) *Store {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Store{cfg: cfg, write: machine.WriteAtomic}
}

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

// The new pair is written to disk before it is returned, so a crash after the return cannot lose it.
// A prepared secret not yet confirmed or abandoned is returned unchanged, so a repeated declaration sends the same pair.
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

func (s *Store) Confirm(tool, key string, session int64) error {
	return s.settle(tool, key, func(e *entryJSON) {
		e.Current, e.Pending, e.Session = e.Pending, "", session
	})
}

// Abandon is used when the server kept the previous secret, or does not protect sessions at all.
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
