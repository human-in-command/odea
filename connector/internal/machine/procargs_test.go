package machine

import (
	"slices"
	"testing"
)

func TestParseProcArgs(t *testing.T) {
	raw := []byte("\x02\x00\x00\x00/usr/local/bin/node\x00\x00\x00node\x00cli.js\x00HOME=/Users/alice\x00")
	got, err := parseProcArgs(raw)
	if err != nil || !slices.Equal(got, []string{"node", "cli.js"}) {
		t.Fatalf("parseProcArgs = %q, %v", got, err)
	}
	for _, bad := range [][]byte{nil, []byte("\x01\x00\x00\x00/bin/sh"), []byte("\x03\x00\x00\x00/bin/sh\x00sh\x00")} {
		if got, err := parseProcArgs(bad); err == nil {
			t.Fatalf("parseProcArgs(%q) = %q, want an error", bad, got)
		}
	}
}
