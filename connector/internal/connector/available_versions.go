package connector

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

const (
	availableVersionEvery = 24 * time.Hour
	maxAvailableVersion   = 64
)

type availableEntry struct {
	version   string
	checkedAt time.Time
	attempted time.Time
	reading   bool
	done      chan struct{}
}

type availableVersions struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*availableEntry
}

func (a *availableVersions) clock() time.Time {
	if a.now == nil {
		return time.Now()
	}
	return a.now()
}

func (a *availableVersions) declared(tool string) (string, time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	entry := a.entries[tool]
	if entry == nil || entry.version == "" {
		return "", time.Time{}
	}
	return entry.version, entry.checkedAt
}

func (a *availableVersions) start(tool string, force bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.entries == nil {
		a.entries = map[string]*availableEntry{}
	}
	entry := a.entries[tool]
	if entry == nil {
		entry = &availableEntry{}
		a.entries[tool] = entry
	}
	now := a.clock()
	if entry.reading || (!force && !dueAvailableReading(entry.attempted, now)) {
		return false
	}
	entry.reading = true
	entry.attempted = now
	entry.done = make(chan struct{})
	return true
}

func (a *availableVersions) pending(tool string) <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if entry := a.entries[tool]; entry != nil && entry.done != nil {
		return entry.done
	}
	return nil
}

func (a *availableVersions) finish(tool string, source func() (string, error)) {
	version, err := readAvailableVersion(source)
	a.mu.Lock()
	defer a.mu.Unlock()
	entry := a.entries[tool]
	entry.reading = false
	defer func() {
		close(entry.done)
		entry.done = nil
	}()
	if err != nil || !validAvailableVersion(version) {
		entry.version = ""
		entry.checkedAt = time.Time{}
		return
	}
	entry.version = normalizeAvailableVersion(version)
	entry.checkedAt = a.clock()
}

func dueAvailableReading(attempted, now time.Time) bool {
	return attempted.IsZero() || now.Sub(attempted) >= availableVersionEvery
}

func readAvailableVersion(source func() (string, error)) (version string, err error) {
	defer func() {
		if r := recover(); r != nil {
			version, err = "", fmt.Errorf("source failed: %T", r)
		}
	}()
	return source()
}

func validAvailableVersion(version string) bool {
	normalized := normalizeAvailableVersion(version)
	if normalized == "" || len(normalized) > maxAvailableVersion || normalized[0] < '0' || normalized[0] > '9' {
		return false
	}
	for i := 0; i < len(normalized); i++ {
		char := normalized[i]
		digit := char >= '0' && char <= '9'
		letter := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
		if !digit && !letter && !strings.ContainsRune(".-+_", rune(char)) {
			return false
		}
	}
	return true
}

func normalizeAvailableVersion(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}

func (c *Connector) availableVersionSource(name string) (func() (string, error), bool) {
	c.mu.Lock()
	inst := c.installations[name]
	state := c.states[name]
	c.mu.Unlock()
	u, ok := c.tool(name).(contract.Updates)
	if !ok || inst == nil || state != "confirmed" || u.AvailableVersionCondition(inst) != "" {
		return nil, false
	}
	return func() (string, error) { return u.AvailableVersion(inst) }, true
}

func (c *Connector) checkAvailableVersion(name string, force, background bool) bool {
	source, ok := c.availableVersionSource(name)
	if !ok || !c.availableVersions.start(name, force) {
		return false
	}
	if background {
		go c.availableVersions.finish(name, source)
	} else {
		c.availableVersions.finish(name, source)
	}
	return true
}

func (c *Connector) RequestAvailableVersion(name string) bool {
	return c.checkAvailableVersion(name, true, true)
}

func (c *Connector) declareAvailableVersion(entry *DeclarationInstallation, name string) {
	c.checkAvailableVersion(name, false, true)
	version, checkedAt := c.availableVersions.declared(name)
	if version == "" {
		return
	}
	checked := checkedAt.UTC().Format(time.RFC3339)
	entry.AvailableVersion = &version
	entry.AvailableCheckedAt = &checked
}
