package main

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/connector"
)

// The "stop" signal is written and read with the same keys, on any system
// (the two senders live in a Windows-only file, the reader is common). They
// diverged once: the senders kept the French key when the reader took the
// English one, every stop on request was refused as an unreadable version,
// and the connector in place was terminated instead of stopping on request.
func TestStopSignalPayloadRoundTrip(t *testing.T) {
	payload := stopPayload("0.2.0")
	if payload["for"] != "0.2.0" || payload["pour"] != "0.2.0" || len(payload) != 2 {
		t.Fatalf("the payload is %v", payload)
	}
	payloadRaw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if purpose := stopPurpose(payloadRaw); purpose != "0.2.0" {
		t.Fatalf("the purpose read is %q", purpose)
	}
	// An older sender, and "for" wins over "pour".
	for _, c := range []struct {
		sig  json.RawMessage
		want string
	}{
		{json.RawMessage(`{"pour":"0.1.0"}`), "0.1.0"}, // an older sender
		{json.RawMessage(`{"for":"0.2.0","pour":"0.1.0"}`), "0.2.0"},
		{json.RawMessage(`{"autre":"0.2.0"}`), ""},
		{nil, ""},
	} {
		if purpose := stopPurpose(c.sig); purpose != c.want {
			t.Errorf("%s: the purpose read is %q, %q expected", string(c.sig), purpose, c.want)
		}
	}
	h := shutdownSignal(&connector.Connector{}, func(string) {})
	// The answer says the purpose it read (the binary's own version may not
	// be a number, as in a test: the answer is then a refusal, which says
	// the purpose all the same).
	payload999, _ := json.Marshal(stopPayload("9.9.9"))
	for _, sig := range []json.RawMessage{payload999, json.RawMessage(`{"pour":"9.9.9"}`)} {
		rawRep, err := h(sig, 0, false)
		var rep signalMessageReply
		if err != nil || json.Unmarshal(rawRep, &rep) != nil || !strings.Contains(rep.Output, "9.9.9") {
			t.Errorf("%s: the purpose read is not said: %s %v", string(sig), string(rawRep), err)
		}
	}
	rawRep, err := h(json.RawMessage(`{"autre":"9.9.9"}`), 0, false)
	var rep signalMessageReply
	if err != nil || json.Unmarshal(rawRep, &rep) != nil || strings.Contains(rep.Output, "9.9.9") {
		t.Errorf("a purpose is read without a known key: %s %v", string(rawRep), err)
	}
}
