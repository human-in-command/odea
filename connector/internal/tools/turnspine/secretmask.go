package turnspine

import (
	"io"
	"strings"
	"sync"
)

const MaskedSecret = "[hidden]"

func MaskSecret(text string, secrets ...string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, MaskedSecret)
		}
	}
	return text
}

const maskHold = 64 << 10

type secretMasker struct {
	mu      sync.Mutex
	w       io.Writer
	secrets []string
	maxLen  int
	buf     []byte
}

func MaskedWriter(out io.Writer, secrets ...string) io.WriteCloser {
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
		return nopCloser{out}
	}
	return &secretMasker{w: out, secrets: active, maxLen: maxLen}
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func (m *secretMasker) Write(chunk []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buf = append(m.buf, chunk...)
	var out string
	if cut := strings.LastIndexByte(string(m.buf), '\n') + 1; cut > 0 {
		out = MaskSecret(string(m.buf[:cut]), m.secrets...)
		m.buf = append(m.buf[:0], m.buf[cut:]...)
	} else if len(m.buf) > maskHold {
		masked := MaskSecret(string(m.buf), m.secrets...)
		end := max(len(masked)-(m.maxLen-1), 0)
		out = masked[:end]
		m.buf = append(m.buf[:0], masked[end:]...)
	}
	if out != "" {
		if _, err := io.WriteString(m.w, out); err != nil {
			return len(chunk), err
		}
	}
	return len(chunk), nil
}

func (m *secretMasker) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.buf) == 0 {
		return nil
	}
	out := MaskSecret(string(m.buf), m.secrets...)
	m.buf = nil
	_, err := io.WriteString(m.w, out)
	return err
}
