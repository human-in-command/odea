package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"odea/connector/internal/machine"
)

// FrenchUse is kept while the French command words remain accepted as aliases.
type FrenchUse struct {
	Total int            `json:"total"`
	Words map[string]int `json:"words"`
	Since time.Time      `json:"since"`
	Last  time.Time      `json:"last"`
}

var frenchLock sync.Mutex

func ReadFrenchUse(file string) FrenchUse {
	var u FrenchUse
	if raw, err := os.ReadFile(file); err == nil && json.Unmarshal(raw, &u) != nil {
		u = FrenchUse{}
	}
	return u
}

// CountFrench is best effort: it never creates the machine folder and never
// fails a command. Two processes writing at once may lose a count, which does
// not change whether the counter still moves.
func CountFrench(file string, words []string) {
	if len(words) == 0 || file == "" {
		return
	}
	if st, err := os.Stat(filepath.Dir(file)); err != nil || !st.IsDir() {
		return
	}
	frenchLock.Lock()
	defer frenchLock.Unlock()
	u := ReadFrenchUse(file)
	if u.Words == nil {
		u.Words = map[string]int{}
	}
	now := time.Now().UTC().Truncate(time.Second)
	if u.Since.IsZero() {
		u.Since = now
	}
	u.Last = now
	for _, w := range words {
		u.Words[w]++
		u.Total++
	}
	if raw, err := json.MarshalIndent(u, "", "  "); err == nil {
		_ = machine.WriteAtomic(file, append(raw, '\n'), 0o600)
	}
}
