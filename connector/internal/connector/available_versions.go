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
	release   contract.Release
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

func (a *availableVersions) declared(tool string) (contract.Release, time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	entry := a.entries[tool]
	if entry == nil || entry.release.Version == "" {
		return contract.Release{}, time.Time{}
	}
	return entry.release, entry.checkedAt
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

func (a *availableVersions) finish(tool string, source func() (contract.Release, error)) {
	release, err := readAvailableVersion(source)
	a.mu.Lock()
	defer a.mu.Unlock()
	entry := a.entries[tool]
	entry.reading = false
	defer func() {
		close(entry.done)
		entry.done = nil
	}()
	if err != nil || !validAvailableRelease(release) {
		entry.release = contract.Release{}
		entry.checkedAt = time.Time{}
		return
	}
	entry.release = normalizeAvailableRelease(release)
	entry.checkedAt = a.clock()
}

func dueAvailableReading(attempted, now time.Time) bool {
	return attempted.IsZero() || now.Sub(attempted) >= availableVersionEvery
}

func readAvailableVersion(source func() (contract.Release, error)) (release contract.Release, err error) {
	defer func() {
		if r := recover(); r != nil {
			release, err = contract.Release{}, fmt.Errorf("source failed: %T", r)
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

func validAvailableRelease(release contract.Release) bool {
	next := release.NewerMajor
	return validAvailableVersion(release.Version) && (next == nil ||
		validAvailableVersion(next.Version) && next.Package != "" && len(next.Package) <= maxAvailableVersion &&
			strings.HasPrefix(next.URL, "https://"))
}

func normalizeAvailableRelease(release contract.Release) contract.Release {
	release.Version = normalizeAvailableVersion(release.Version)
	if release.NewerMajor != nil {
		next := *release.NewerMajor
		next.Version = normalizeAvailableVersion(next.Version)
		release.NewerMajor = &next
	}
	return release
}

func (c *Connector) availableVersionSource(name string) (func() (contract.Release, error), bool) {
	c.mu.Lock()
	inst := c.installations[name]
	state := c.states[name]
	c.mu.Unlock()
	u, ok := c.tool(name).(contract.Updates)
	if !ok || inst == nil || state != "confirmed" || u.AvailableVersionCondition(inst) != "" {
		return nil, false
	}
	return func() (contract.Release, error) { return u.AvailableVersion(inst) }, true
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
	release, checkedAt := c.availableVersions.declared(name)
	if release.Version == "" {
		return
	}
	checked := checkedAt.UTC().Format(time.RFC3339)
	entry.AvailableVersion = &release.Version
	entry.NewerMajor = release.NewerMajor
	entry.AvailableCheckedAt = &checked
}
