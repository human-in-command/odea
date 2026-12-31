package zcode

import (
	"os"
	"path/filepath"

	"odea/connector/internal/state"
)

func move(de, toPath string) error {
	if err := os.Rename(de, toPath); err == nil {
		return nil
	}
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	if err := os.WriteFile(toPath, b, 0o600); err != nil {
		return err
	}
	return os.Remove(de)
}

func (z *ZCode) inProgressFolder(key string) string {
	return filepath.Join(z.stateDir, inProgressFolder, state.Safe(key))
}

func agoraMessages(unread string) []string {
	var out []string
	for _, f := range files(unread) {
		if identOf(filepath.Base(f)) != "" {
			out = append(out, f)
		}
	}
	return out
}

// Exhausted GLM plan: no turn before the resume; the messages wait in the box.
func (z *ZCode) drive(l *zcodeDelivery) {
	z.lmu.Lock()
	r := z.byKey(l.key)
	if r == nil || r.Terminated {
		z.lmu.Unlock()
		return
	}
	// The lock is released BEFORE: handleHold takes z.lmu again, and a sync.Mutex is not
	// reentrant.
	z.lmu.Unlock()
	z.handleHold(r, l)
}
