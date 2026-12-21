package installation

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
)

func TestExplicitRepositoriesFollowToolAndRepositoryNames(t *testing.T) {
	root := t.TempDir()
	var folders []string
	for _, name := range []string{"first", "second", "third", "fourth"} {
		folder := filepath.Join(root, name)
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	conf := &config.MachineConfig{Tools: map[string]*config.ToolConfig{
		"zcode":       {Repositories: map[string]string{"b": folders[3], "a": folders[2]}},
		"claude-code": {Repositories: map[string]string{"b": folders[1], "a": folders[0]}},
	}}
	var want []string
	for _, folder := range folders {
		want = append(want, machine.RealPath(folder))
	}
	got := ExplicitRepositories(conf, map[string]bool{"zcode": true, "claude-code": true})
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
