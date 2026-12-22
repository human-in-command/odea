package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// Default refresh and retry intervals for GET /api/v3/connector/catalog.
const (
	DefaultRefreshInterval = time.Hour
	DefaultRetryInterval   = 5 * time.Minute
)

// Path is the connector API route for fetching the model catalog.
const Path = "/api/v3/connector/catalog"

type persistedCatalog struct {
	ETag    string                     `json:"etag,omitempty"`
	Catalog apiv3.ModelCatalogResponse `json:"catalog"`
}

// Store maintains the connector's in-memory catalog snapshot, its ETag, and
// its 0600 disk cache in the connector state directory.
type Store struct {
	mu          sync.RWMutex
	writeMu     sync.Mutex
	path        string
	snapshot    *Snapshot
	etag        string
	lastSuccess time.Time
	lastAttempt time.Time
	now         func() time.Time
	journal     func(string)
}

// NewStore creates a Store backed by path (empty for memory-only) and loads any
// valid cached catalog already persisted on disk.
func NewStore(path string, journal func(string)) *Store {
	s := &Store{
		path:    path,
		now:     time.Now,
		journal: journal,
	}
	if path != "" {
		if err := s.Load(); err != nil && !os.IsNotExist(err) && s.journal != nil {
			s.journal(fmt.Sprintf("catalog: ignoring unreadable disk cache (%v)", err))
		}
	}
	return s
}

// Load reads and activates a previously persisted catalog file from disk.
func (s *Store) Load() error {
	if s == nil || s.path == "" {
		return nil
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var p persistedCatalog
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if !hasCatalogContent(p.Catalog) {
		return fmt.Errorf("empty catalog cache")
	}
	snap := NewSnapshot(p.Catalog)
	etag := normalizeETag(p.ETag, p.Catalog.Version)
	s.mu.Lock()
	s.snapshot = snap
	s.etag = etag
	s.mu.Unlock()
	return nil
}

func hasCatalogContent(c apiv3.ModelCatalogResponse) bool {
	return c.Version != "" ||
		len(c.WindowSuffixes) > 0 ||
		len(c.Providers) > 0 ||
		len(c.Tools) > 0 ||
		len(c.Families) > 0 ||
		len(c.Models) > 0
}

func normalizeETag(headerETag, version string) string {
	if t := stringsTrimmed(headerETag); t != "" {
		return t
	}
	if v := stringsTrimmed(version); v != "" {
		return fmt.Sprintf("%q", v)
	}
	return ""
}

func stringsTrimmed(s string) string {
	return string(bytes.TrimSpace([]byte(s)))
}

// Snapshot returns the current cached Snapshot, or nil when none has been
// fetched or loaded from disk yet.
func (s *Store) Snapshot() *Snapshot {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

// ETag returns the currently stored ETag header value.
func (s *Store) ETag() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.etag
}

// NeedsRefresh reports whether a conditional fetch should run now based on the
// last successful refresh and retry backoff intervals.
func (s *Store) NeedsRefresh() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.now()
	if s.lastSuccess.IsZero() {
		return s.lastAttempt.IsZero() || now.Sub(s.lastAttempt) >= DefaultRetryInterval
	}
	if now.Sub(s.lastSuccess) < DefaultRefreshInterval {
		return false
	}
	return s.lastAttempt.IsZero() || now.Sub(s.lastAttempt) >= DefaultRetryInterval
}

// Refresh executes a conditional fetch with the stored ETag, updating memory
// and 0600 disk cache on 200 OK, keeping the cached snapshot on 304 Not
// Modified, and falling back safely to the existing snapshot on errors.
func (s *Store) Refresh(fetch func(etag string) (api.ConditionalResponse, error)) (bool, error) {
	if s == nil || fetch == nil {
		return false, nil
	}
	s.mu.RLock()
	etag := s.etag
	s.mu.RUnlock()

	resp, err := fetch(etag)
	now := s.now()
	if err != nil {
		s.mu.Lock()
		s.lastAttempt = now
		s.mu.Unlock()
		return false, err
	}
	if resp.NotModified {
		s.mu.Lock()
		s.lastAttempt = now
		s.lastSuccess = now
		if t := stringsTrimmed(resp.ETag); t != "" {
			s.etag = t
		}
		s.mu.Unlock()
		return false, nil
	}

	var dto apiv3.ModelCatalogResponse
	if err := json.Unmarshal(resp.Raw, &dto); err != nil {
		s.mu.Lock()
		s.lastAttempt = now
		s.mu.Unlock()
		return false, fmt.Errorf("decode catalog: %w", err)
	}
	if !hasCatalogContent(dto) {
		s.mu.Lock()
		s.lastAttempt = now
		s.mu.Unlock()
		if s.journal != nil {
			s.journal("catalog: refused empty catalog response, keeping previous snapshot")
		}
		return false, errors.New("catalog response has no content")
	}
	snap := NewSnapshot(dto)
	newETag := normalizeETag(resp.ETag, dto.Version)
	if err := s.persist(persistedCatalog{ETag: newETag, Catalog: dto}); err != nil && s.journal != nil {
		s.journal(fmt.Sprintf("catalog: failed to persist cache (%v)", err))
	}

	s.mu.Lock()
	s.snapshot = snap
	s.etag = newETag
	s.lastAttempt = now
	s.lastSuccess = now
	s.mu.Unlock()
	return true, nil
}

func (s *Store) persist(p persistedCatalog) error {
	if s.path == "" {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return err
	}
	return machine.WriteAtomic(s.path, buf.Bytes(), 0o600)
}

// ContextWindow implements contract.CatalogReader.
func (s *Store) ContextWindow(model string) int {
	return s.Snapshot().ContextWindow(model)
}

// IsRetired implements contract.CatalogReader.
func (s *Store) IsRetired(tool, model string) bool {
	return s.Snapshot().IsRetired(tool, model)
}

// FallbackModels implements contract.CatalogReader.
func (s *Store) FallbackModels(tool string) []contract.CatalogModel {
	return s.Snapshot().FallbackModels(tool)
}
