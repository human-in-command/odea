package turnspine

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

var EntryWatchStep = 25 * time.Millisecond

type stdoutEntryProbe struct {
	Type       string `json:"type"`
	Subtype    string `json:"subtype"`
	IsError    bool   `json:"is_error"`
	Role       string `json:"role"`
	Error      any    `json:"error"`
	StopReason string `json:"stopReason"`
	StopSC     string `json:"stop_reason"`
	Status     int    `json:"status"`
	StatusCode int    `json:"statusCode"`
	StatusSC   int    `json:"status_code"`
	Reason     *struct {
		Kind  string `json:"kind"`
		Error any    `json:"error"`
	} `json:"reason"`
	Message json.RawMessage `json:"message"`
}

func StdoutLineProvesEntry(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var ev stdoutEntryProbe
	if json.Unmarshal([]byte(trimmed), &ev) != nil {
		return false
	}
	if ev.IsError || ev.Error != nil {
		return false
	}
	if ev.StopReason == "error" || ev.StopReason == "aborted" || ev.StopSC == "error" || ev.StopSC == "aborted" {
		return false
	}
	if ev.Status >= 400 || ev.StatusCode >= 400 || ev.StatusSC >= 400 {
		return false
	}
	if ev.Reason != nil && (ev.Reason.Kind == "error" || ev.Reason.Error != nil) {
		return false
	}
	var msgRole string
	if len(ev.Message) > 0 && ev.Message[0] == '{' {
		var msg struct {
			Role       string `json:"role"`
			StopReason string `json:"stopReason"`
		}
		if json.Unmarshal(ev.Message, &msg) == nil {
			if msg.StopReason == "error" || msg.StopReason == "aborted" {
				return false
			}
			msgRole = msg.Role
		}
	}
	switch ev.Type {
	case "step_start", "text", "odea_text", "step_finish", "tool_use",
		"tool_call", "tool_result", "thinking", "assistant",
		"message_update", "tool_execution_start", "usage", "final", "end":
		return true
	case "message_end":
		return msgRole == "assistant"
	case "result":
		return ev.Subtype == "success"
	case "":
		return ev.Role == "assistant" || ev.Role == "tool"
	default:
		return false
	}
}

func StartEntryWatch[C Conv](h AckHooks[C], cv C, t Turn, key string, ids []string) (stop func()) {
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 || t == nil || h == nil {
		return func() {}
	}
	stopCh := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		watchTurnEntry(h, cv, t, key, clean, stopCh)
	}()
	return func() {
		once.Do(func() { close(stopCh) })
		wg.Wait()
	}
}

func watchTurnEntry[C Conv](h AckHooks[C], cv C, t Turn, key string, ids []string, stopCh <-chan struct{}) {
	_, outputPath, _ := t.Fingerprint()
	if outputPath != "" {
		watchFileEntry(h, cv, t, key, ids, outputPath, stopCh)
		return
	}
	if p, ok := t.(*Process); ok && p.output != nil {
		watchBoundedEntry(h, cv, t, key, ids, p.output, stopCh)
	}
}

func confirmEarlyEntry[C Conv](h AckHooks[C], cv C, key string, ids []string) {
	h.SpineLock()
	terminated := cv.SpineTerminated()
	h.SpineUnlock()
	if terminated {
		return
	}
	Acknowledge(h, key, ids)
}

func scanLinesForEntry(buf *string) bool {
	for {
		idx := strings.IndexByte(*buf, '\n')
		if idx < 0 {
			return false
		}
		line := (*buf)[:idx]
		*buf = (*buf)[idx+1:]
		if StdoutLineProvesEntry(line) {
			return true
		}
	}
}

func watchFileEntry[C Conv](h AckHooks[C], cv C, t Turn, key string, ids []string, path string, stopCh <-chan struct{}) {
	step := EntryWatchStep
	if step <= 0 {
		step = 25 * time.Millisecond
	}
	ticker := time.NewTicker(step)
	defer ticker.Stop()

	var offset int64
	var pending string
	readNew := func() bool {
		f, err := os.Open(path)
		if err != nil {
			return false
		}
		defer func() { _ = f.Close() }()
		if offset > 0 {
			if _, err := f.Seek(offset, io.SeekStart); err != nil {
				return false
			}
		}
		chunk, err := io.ReadAll(f)
		if err != nil && len(chunk) == 0 {
			return false
		}
		offset += int64(len(chunk))
		pending += string(chunk)
		return scanLinesForEntry(&pending)
	}

	for {
		if readNew() {
			confirmEarlyEntry(h, cv, key, ids)
			return
		}
		select {
		case <-stopCh:
			return
		case <-t.Finished():
			return
		case <-ticker.C:
		}
	}
}

func watchBoundedEntry[C Conv](h AckHooks[C], cv C, t Turn, key string, ids []string, b *Bounded, stopCh <-chan struct{}) {
	offset := 0
	var pending string
	check := func() bool {
		s := b.String()
		if len(s) < offset {
			offset = 0
			pending = ""
		}
		if len(s) == offset {
			return false
		}
		pending += s[offset:]
		offset = len(s)
		return scanLinesForEntry(&pending)
	}

	for {
		if check() {
			confirmEarlyEntry(h, cv, key, ids)
			return
		}
		select {
		case <-stopCh:
			return
		case <-t.Finished():
			return
		case <-b.notify:
		}
	}
}
