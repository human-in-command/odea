package turnspine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func textCore(t *testing.T) (*Core[*recConv], *recConv, string) {
	t.Helper()
	dir := t.TempDir()
	core := NewCore[*recConv]("toolx", nil, nil, nil)
	core.FileState = filepath.Join(dir, "state.json")
	core.TurnsFolder = filepath.Join(dir, "turns")
	core.OffService = nil
	core.LaunchFile = nil
	core.Sleep = func(time.Duration) {}
	core.Wrap = func(argv []string, _ *[]string) []string { return argv }
	core.CollectFacts = func(*recConv, string, string) Facts { return Facts{} }
	core.Resumable = func(*recConv) bool { return false }
	conv := &recConv{Record: Record{Key: "k1", Job: "k1", FirstDone: make(chan struct{})}}
	conv.SetSpineAwaitsFirst(true)
	core.Convs["k1"] = conv
	return &core, conv, dir
}

func TestTextThatCannotBeWrittenStartsNothing(t *testing.T) {
	core, conv, dir := textCore(t)
	if err := os.WriteFile(core.TurnsFolder, []byte("a file, not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LaunchPrompt(core, conv, "text")
	if err == nil || !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "then retry") {
		t.Fatalf("err = %v", err)
	}
	if !conv.SpineTerminated() || conv.SpineAwaitsFirst() {
		t.Fatal("the declared session stays open")
	}
}

func TestTextFileIsNeverReused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "turn.prompt")
	if err := WritePromptAt(path, "first"); err != nil {
		t.Fatal(err)
	}
	if err := WritePromptAt(path, "second"); err == nil {
		t.Fatal("an existing file was written over")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "first" {
		t.Fatalf("content %q", raw)
	}
}

func TestRetriedFirstTurnReadsTheSameTextThenRemovesIt(t *testing.T) {
	core, conv, dir := textCore(t)
	var read []string
	core.Start = func(_ []string, _ string, _ []string, input string) (Turn, error) {
		raw, err := os.ReadFile(input)
		if err != nil {
			return nil, err
		}
		read = append(read, string(raw))
		return &doneTurn{errs: "busy"}, nil
	}
	core.FirstRetry = func(_ *recConv, _, _ string, attempt int, _ time.Time) time.Duration {
		if attempt == 0 {
			return time.Nanosecond
		}
		return 0
	}
	prompt, err := LaunchPrompt(core, conv, "text")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LaunchTurn(core, conv, []string{"/bin/tool"}, dir, nil, prompt); err != nil {
		t.Fatal(err)
	}
	core.Jobs.Wait()
	if len(read) != 2 || read[0] != "text" || read[1] != "text" {
		t.Fatalf("read %q", read)
	}
	if _, err := os.Stat(prompt.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file is still there: %v", err)
	}
}
