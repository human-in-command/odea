package operations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

type BlockVersionEntry struct {
	Version  int64  `json:"version"`
	Content  string `json:"content,omitempty"`
	Archived bool   `json:"archived,omitempty"`
}

type sessionBlockCache struct {
	Blocks map[string]BlockVersionEntry `json:"blocks"`
	Read   map[string]BlockVersionEntry `json:"read,omitempty"`
}

type BlockVersionCache struct {
	mu       sync.Mutex
	filePath string
	loaded   bool
	sessions map[string]*sessionBlockCache
}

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
	if sc.Read == nil {
		sc.Read = map[string]BlockVersionEntry{}
	}
	return sc
}

func (c *BlockVersionCache) RememberRead(sessionID int64, entries map[string]BlockVersionEntry) {
	if c == nil || len(entries) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	session := c.sessionLocked(sessionID)
	for blockID, entry := range entries {
		if blockID == "" || entry.Version <= 0 {
			continue
		}
		session.Read[blockID] = entry
	}
	c.saveLocked()
}

func (c *BlockVersionCache) LookupRead(sessionID int64, blockID string) (BlockVersionEntry, bool) {
	if c == nil || blockID == "" {
		return BlockVersionEntry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.sessionLocked(sessionID).Read[blockID]
	return entry, ok
}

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
