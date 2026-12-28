package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// BlockVersionEntry holds the last-read version and text content of a block
// for a given session, so `odea doc edit` can send the expected version
// automatically and compute a diff on stale_version conflicts.
type BlockVersionEntry struct {
	Version int64  `json:"version"`
	Content string `json:"content,omitempty"`
}

type sessionBlockCache struct {
	Blocks map[string]BlockVersionEntry `json:"blocks"`
}

// BlockVersionCache stores per-session block versions in memory and optionally
// persists them to a JSON file in the connector state directory.
type BlockVersionCache struct {
	mu       sync.Mutex
	filePath string
	loaded   bool
	sessions map[string]*sessionBlockCache
}

// NewBlockVersionCache creates a cache backed by filePath (empty: memory only).
func NewBlockVersionCache(filePath string) *BlockVersionCache {
	return &BlockVersionCache{
		filePath: filePath,
		sessions: map[string]*sessionBlockCache{},
	}
}

func (c *BlockVersionCache) loadLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	if c.filePath == "" {
		return
	}
	raw, err := os.ReadFile(c.filePath)
	if err != nil {
		return
	}
	var data map[string]*sessionBlockCache
	if json.Unmarshal(raw, &data) == nil && data != nil {
		c.sessions = data
	}
}

func (c *BlockVersionCache) saveLocked() {
	if c.filePath == "" {
		return
	}
	raw, err := json.Marshal(c.sessions)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.filePath), 0o700)
	tmp := c.filePath + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, c.filePath)
	}
}

func (c *BlockVersionCache) sessionLocked(sessionID int64) *sessionBlockCache {
	c.loadLocked()
	key := strconv.FormatInt(sessionID, 10)
	sc := c.sessions[key]
	if sc == nil {
		sc = &sessionBlockCache{
			Blocks: map[string]BlockVersionEntry{},
		}
		c.sessions[key] = sc
	}
	if sc.Blocks == nil {
		sc.Blocks = map[string]BlockVersionEntry{}
	}
	return sc
}

// RememberBlock stores the last-read version and content for blockID.
func (c *BlockVersionCache) RememberBlock(sessionID int64, blockID string, version int64, content string) {
	if c == nil || blockID == "" || version <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	sc := c.sessionLocked(sessionID)
	sc.Blocks[blockID] = BlockVersionEntry{Version: version, Content: content}
	c.saveLocked()
}

// LookupBlock returns the last-read version and content for blockID, if cached.
func (c *BlockVersionCache) LookupBlock(sessionID int64, blockID string) (BlockVersionEntry, bool) {
	if c == nil || blockID == "" {
		return BlockVersionEntry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	sc := c.sessionLocked(sessionID)
	e, ok := sc.Blocks[blockID]
	if !ok {
		return BlockVersionEntry{}, false
	}
	return e, true
}
