package contract

import "testing"

func TestShimReplyDecodesOlderAndNewerFields(t *testing.T) {
	var nilReply *ShimReply
	if nilReply.Output() != "" || nilReply.Refusal() != "" {
		t.Fatalf("nil ShimReply should return empty strings")
	}
	if err := nilReply.Decode(&struct{}{}); err == nil {
		t.Fatalf("nil ShimReply Decode should fail")
	}

	reply := NewShimReply(struct {
		Code        int    `json:"code"`
		Output      string `json:"output"`
		Refusal     string `json:"refusal,omitempty"`
		Decision    string `json:"decision,omitempty"`
		InputSHA256 string `json:"input_sha256,omitempty"`
	}{
		Code:        0,
		Output:      "Odea — welcome",
		Refusal:     "excluded",
		Decision:    "allow",
		InputSHA256: "abc123",
	})
	if reply.Output() != "Odea — welcome" {
		t.Fatalf("Output() = %q", reply.Output())
	}
	if reply.Refusal() != "excluded" {
		t.Fatalf("Refusal() = %q", reply.Refusal())
	}
	var decoded struct {
		Decision    string `json:"decision"`
		InputSHA256 string `json:"input_sha256"`
	}
	if err := reply.Decode(&decoded); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.Decision != "allow" || decoded.InputSHA256 != "abc123" {
		t.Fatalf("decoded = %+v", decoded)
	}
}
