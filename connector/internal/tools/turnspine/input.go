package turnspine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
)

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

func PipePrompt(root, unit, text string) (PromptFile, error) {
	path, err := WritePrompt(root, unit, text)
	return PromptFile{Path: path, Piped: true}, err
}

func LaunchPrompt[C BaseConv](core *Core[C], conv C, text string) (PromptFile, error) {
	prompt, err := PipePrompt(core.SpineTurnsRoot(), TurnUnitName(core.Tool, conv.SpineName()), text)
	if err != nil {
		Abandon(core, conv)
		return PromptFile{}, contract.NewRefusal("%s not started: %v", core.Tool, err)
	}
	return prompt, nil
}

func Abandon[C BaseConv](core *Core[C], conv C) {
	core.Mu.Lock()
	conv.SetSpineTerminated(true)
	conv.SetSpineAwaitsFirst(false)
	core.Mu.Unlock()
	core.SpinePersist()
}

func WritePrompt(root, unit, text string) (string, error) {
	file, err := createPrompt(root, unit)
	if err == nil {
		_, err = file.WriteString(text)
		if err = errors.Join(err, file.Close()); err != nil {
			_ = os.Remove(file.Name())
		}
	}
	if err != nil {
		return "", promptError(root, err)
	}
	return file.Name(), nil
}

func WritePromptAt(path, text string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = file.WriteString(text)
		if err = errors.Join(err, file.Close()); err != nil {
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
