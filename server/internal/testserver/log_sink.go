package testserver

import (
	"strings"
	"sync"
)

type LogSink struct {
	mu      sync.Mutex
	written strings.Builder
}

func (sink *LogSink) Write(line []byte) (int, error) {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	return sink.written.Write(line)
}

func (sink *LogSink) String() string {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	return sink.written.String()
}
