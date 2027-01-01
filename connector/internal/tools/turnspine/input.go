package turnspine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
)

// PromptFile is a turn's text on disk, removed with the turn's outputs. Piped: the tool reads it as standard input.
type PromptFile struct {
	Path  string
	Piped bool
}

func (p PromptFile) Input() string {
	if p.Piped {
		return p.Path
	}
	return ""
}

func (p PromptFile) Remove() {
	if p.Path != "" {
		_ = os.Remove(p.Path)
	}
}

// PipePrompt keeps a turn's text for the tool's standard input.
func PipePrompt(root, unit, text string) (PromptFile, error) {
	path, err := WritePrompt(root, unit, text)
	return PromptFile{Path: path, Piped: true}, err
}

// LaunchPrompt writes a declared session's first text; the session is closed when it cannot be.
func LaunchPrompt[C BaseConv](c *Core[C], cv C, text string) (PromptFile, error) {
	prompt, err := PipePrompt(c.SpineTurnsRoot(), TurnUnitName(c.Tool, cv.SpineName()), text)
	if err != nil {
		Abandon(c, cv)
		return PromptFile{}, contract.NewRefusal("%s not started: %v", c.Tool, err)
	}
	return prompt, nil
}

func Abandon[C BaseConv](c *Core[C], cv C) {
	c.Mu.Lock()
	cv.SetSpineTerminated(true)
	cv.SetSpineAwaitsFirst(false)
	c.Mu.Unlock()
	c.SpinePersist()
}

// WritePrompt creates a new file only the account can read: a command line is readable by other accounts.
func WritePrompt(root, unit, text string) (string, error) {
	f, err := createPrompt(root, unit)
	if err == nil {
		_, err = f.WriteString(text)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(f.Name())
		}
	}
	if err != nil {
		return "", promptError(root, err)
	}
	return f.Name(), nil
}

// WritePromptAt is WritePrompt at a path the caller can find again.
func WritePromptAt(path, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.WriteString(text)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(path)
		}
	}
	if err != nil {
		return promptError(filepath.Dir(path), err)
	}
	return nil
}

func promptError(root string, err error) error {
	return fmt.Errorf("the turn's text could not be written to a private file in %s (%w): free disk space or restore write access to that folder, then retry", filepath.Clean(root), err)
}

func createPrompt(root, unit string) (*os.File, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return os.CreateTemp(root, state.Safe(unit)+"-*.prompt")
}
