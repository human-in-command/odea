package main

// Windows throwaway files (odea-<code>.txt in $TEMP) are deleted only after a successful send, never after a refusal, so the message can be corrected and resent.
// Only a plain odea-*.txt file in a temp folder is ever erased.

import (
	"os"
	"path/filepath"
	"strings"
)

// Lstat, not Stat: a link is never erased; temp folders are compared with os.SameFile, not by spelling.
func throwawayFile(path string, temporaryOnes []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if ok, _ := filepath.Match("odea-*.txt", strings.ToLower(filepath.Base(abs))); !ok {
		return false
	}
	st, err := os.Lstat(abs)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	folder, err := os.Stat(filepath.Dir(abs))
	if err != nil {
		return false
	}
	for _, t := range temporaryOnes {
		if t == "" {
			continue
		}
		if dt, err := os.Stat(t); err == nil && os.SameFile(folder, dt) {
			return true
		}
	}
	return false
}

func tempDirs() []string {
	return []string{os.Getenv("TEMP"), os.Getenv("TMPDIR"), os.TempDir()}
}

func deleteThrowaway(path string) {
	if path != "" && throwawayFile(path, tempDirs()) {
		os.Remove(path)
	}
}
