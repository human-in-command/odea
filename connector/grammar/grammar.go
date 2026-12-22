// Package grammardata holds the data of the `odea` command: the grammar, split
// into one JSON file per family of commands plus `shared.json` for what every
// command uses. The files are embedded in the binary and handed over in a
// fixed order; the package `internal/grammar` assembles and checks them.
package grammardata

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
)

//go:embed *.json
var embedded embed.FS

// File is one embedded grammar file.
type File struct {
	Name string
	Data []byte
}

// Shared is the file read first: limits, codes, constants, texts, topics,
// global options and hints.
const Shared = "shared.json"

// order is the fixed order of assembly: it decides the order of the families
// in `odea help`. A file missing from this list is refused at load.
var order = []string{
	Shared,
	"read.json",
	"write.json",
	"requests.json",
	"threads.json",
	"documents.json",
	"my-session.json",
	"others.json",
	"machines.json",
	"help.json",
}

// Files returns the embedded files in the order of assembly.
func Files() ([]File, error) {
	known := make(map[string]bool, len(order))
	files := make([]File, 0, len(order))
	for _, name := range order {
		data, err := embedded.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("grammar file %s: %w", name, err)
		}
		known[name] = true
		files = append(files, File{Name: name, Data: data})
	}
	all, err := fs.Glob(embedded, "*.json")
	if err != nil {
		return nil, err
	}
	sort.Strings(all)
	for _, name := range all {
		if !known[name] {
			return nil, fmt.Errorf("grammar file %s is not in the order of assembly", name)
		}
	}
	return files, nil
}
