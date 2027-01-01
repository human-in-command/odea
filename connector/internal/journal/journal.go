// Package journal: the service log, for when no service manager keeps its output (Windows: the scheduled task has no journald).
package journal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	MaxSize = 1 << 20
	Files   = 5
)

func Rotate(path string) error {
	st, err := os.Stat(path)
	if err != nil || st.Size() < MaxSize {
		return nil
	}
	for i := Files - 2; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", path, i)
		if _, err := os.Stat(src); err == nil {
			dst := fmt.Sprintf("%s.%d", path, i+1)
			_ = os.Remove(dst)
			if err := os.Rename(src, dst); err != nil {
				return err
			}
		}
	}
	dst := path + ".1"
	_ = os.Remove(dst)
	return os.Rename(path, dst)
}

func Open(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := Rotate(path); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
}

// Rotation is attempted but not required: on Windows the service keeps the file open and the rename fails, and the line is appended anyway.
func Append(path, origin, message string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	_ = Rotate(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	message = strings.Join(strings.Fields(message), " ") // a single line
	_, err = fmt.Fprintf(f, "%s %s: %s\n", time.Now().Format("2006-01-02T15:04:05"), origin, message)
	return err
}
