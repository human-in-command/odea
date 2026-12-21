package shim

import "testing"

// A hook input written on Windows (UTF-8 byte order mark at the head) reads
// like the others.
func TestJSONInputWithBOM(t *testing.T) {
	isWrite := func(_ []string, name string) bool { return name == "write" }
	bom := []byte("\xef\xbb\xbf{\"agent_id\":\"sub-1\",\"tool_name\":\"Bash\",\"tool_input\":{\"command\":\"odea write 1\"}}")
	if got := SubagentRefusalBytes(bom, isWrite); got == "" {
		t.Fatalf("expected refusal with UTF-8 BOM, got empty")
	}
	if got := SubagentRefusalBytes([]byte("pas du json"), isWrite); got != "" {
		t.Fatalf("expected empty on invalid JSON, got %q", got)
	}
	if got := SubagentRefusalBytes(nil, isWrite); got != "" {
		t.Fatalf("expected empty on nil, got %q", got)
	}
}
