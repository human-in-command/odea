package testhttp

import (
	"bytes"
	"sync"
)

type SyncedLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *SyncedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *SyncedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
