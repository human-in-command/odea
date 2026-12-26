package mcpconf

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// ProjectRead is the result of reading a folder's `.mcp.json`.
type ProjectRead struct {
	Path      string
	Present   bool
	Servers   []Server
	Notes     []string
	RawActive []string // names of all non-disabled entries in mcpServers (including malformed ones)
}

// ReadProjectFile reads and parses `<folder>/.mcp.json`. When `.mcp.json` does
// not exist, Present is false and err is nil. Symlinks, oversized files, and
// unreadable JSON return an error so callers can fail closed.
func ReadProjectFile(folder string) (ProjectRead, error) {
	if folder == "" {
		return ProjectRead{}, nil
	}
	path := filepath.Join(folder, ".mcp.json")
	if IsSymlink(path) {
		return ProjectRead{Path: path, Present: true}, fmt.Errorf("%s is a symlink", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ProjectRead{Path: path, Present: false}, nil
		}
		return ProjectRead{Path: path, Present: true}, fmt.Errorf("cannot read %s", path)
	}
	if len(raw) > MaxFileSize {
		return ProjectRead{Path: path, Present: true}, fmt.Errorf("%s exceeds %d bytes", path, MaxFileSize)
	}
	var doc projectFileJSON
	if json.Unmarshal(raw, &doc) != nil || !doc.present {
		return ProjectRead{Path: path, Present: true}, fmt.Errorf("%s is not valid JSON", path)
	}
	servers, notes := parseProjectDoc(doc)
	return ProjectRead{
		Path:      path,
		Present:   true,
		Servers:   servers,
		Notes:     notes,
		RawActive: activeEntryNames(doc),
	}, nil
}

type projectFileJSON struct {
	MCPServers map[string]json.RawMessage `json:"mcpServers"`
	present    bool
}

func (p *projectFileJSON) UnmarshalJSON(raw []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return err
	}
	if top == nil {
		return nil
	}
	p.present = true
	if serversRaw, ok := top["mcpServers"]; ok && !isJSONNull(serversRaw) {
		_ = json.Unmarshal(serversRaw, &p.MCPServers)
	}
	return nil
}

// activeEntryNames returns the sorted names of all entries in doc.MCPServers
// that are not explicitly disabled (`"disabled": true`).
func activeEntryNames(doc projectFileJSON) []string {
	if len(doc.MCPServers) == 0 {
		return nil
	}
	var names []string
	for name, val := range doc.MCPServers {
		if isEntryDisabled(val) {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
