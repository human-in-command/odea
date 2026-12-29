package opencode

import (
	"io"
	"strings"
	"sync"
)

// The server reads its password only from the environment and its tools inherit it, so the model may
// print it by its tools under a form not masked here: what the helper relays has the password replaced.
const maskedSecret = "[hidden]"

// maskSecret (pure): replaces any occurrence of secrets with maskedSecret.
func maskSecret(text string, secrets ...string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, maskedSecret)
		}
	}
	return text
}

const maskHold = 64 << 10 // a line longer than this is flushed, keeping a tail the size of the longest secret

// secretMasker: an io.Writer that replaces secrets by maskedSecret in what passes.
// It writes complete lines at once (a secret cut across two writes is still seen) and
// keeps a partial line until its end or Close.
type secretMasker struct {
	mu      sync.Mutex
	w       io.Writer
	secrets []string
	maxLen  int
	buf     []byte
}

// maskedWriter: w itself when there is no secret to hide.
func maskedWriter(w io.Writer, secrets ...string) io.WriteCloser {
	var active []string
	maxLen := 0
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		active = append(active, secret)
		if len(secret) > maxLen {
			maxLen = len(secret)
		}
	}
	if len(active) == 0 {
		return nopCloser{w}
	}
	return &secretMasker{w: w, secrets: active, maxLen: maxLen}
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func (m *secretMasker) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, p...)
	cut := strings.LastIndexByte(string(m.buf), '\n') + 1
	if cut == 0 && len(m.buf) > maskHold {
		cut = len(m.buf) - (m.maxLen - 1)
	}
	if cut > 0 {
		out := maskSecret(string(m.buf[:cut]), m.secrets...)
		m.buf = append(m.buf[:0], m.buf[cut:]...)
		if _, err := io.WriteString(m.w, out); err != nil {
			return len(p), err
		}
	}
	return len(p), nil
}

// Close: the end of the partial line, masked.
func (m *secretMasker) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.buf) == 0 {
		return nil
	}
	out := maskSecret(string(m.buf), m.secrets...)
	m.buf = nil
	_, err := io.WriteString(m.w, out)
	return err
}
