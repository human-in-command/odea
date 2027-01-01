package grammardata

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
)

//go:embed *.json
var embedded embed.FS

type File struct {
	Name string
	Data []byte
}

const Shared = "shared.json"

var order = []string{
	Shared,
	"read.json",
	"write.json",
	"requests.json",
	"threads.json",
	"documents.json",
	"my-session.json",
	"others.json",
	"structures.json",
	"machines.json",
	"help.json",
}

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
