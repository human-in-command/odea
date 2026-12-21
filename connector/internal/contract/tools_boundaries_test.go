package contract

import (
	"testing"
)

func TestMeasureWelcome(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		wantChars int
		wantBytes int
	}{
		{name: "empty", text: "", wantChars: 0, wantBytes: 2},
		{name: "ascii", text: "hello", wantChars: 5, wantBytes: 7},
		{name: "escapes", text: "a\"b\\c\n\r\t\b\f\x01", wantChars: 11, wantBytes: 25},
		{name: "html chars unescaped", text: "<a&b>", wantChars: 5, wantBytes: 7},
		{name: "utf8 and astral rune", text: "é😀", wantChars: 3, wantBytes: 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chars, bytesRead := MeasureWelcome(tc.text)
			if chars != tc.wantChars || bytesRead != tc.wantBytes {
				t.Fatalf("MeasureWelcome(%q) = (%d, %d), want (%d, %d)",
					tc.text, chars, bytesRead, tc.wantChars, tc.wantBytes)
			}
		})
	}
}

func TestSignalTypesZeroAndPopulated(t *testing.T) {
	allowed := true
	subagent := false
	req := SignalRequest{
		Signal:  Signal{Tool: "zcode", Key: "k1", Repository: "/repo", Cwd: "/repo"},
		PeerPID: 42,
		HasPID:  true,
	}
	if req.Signal.Tool != "zcode" || req.PeerPID != 42 || !req.HasPID {
		t.Fatalf("unexpected SignalRequest: %+v", req)
	}
	rep := SignalReply{
		Code:           0,
		Allowed:        &allowed,
		IncludeAllowed: true,
		Reason:         "ok",
		Subagent:       &subagent,
		Messages:       "hi",
		WithMessages:   true,
		Hand:           "h1",
		WithHand:       true,
	}
	if !*rep.Allowed || *rep.Subagent || !rep.WithMessages || !rep.WithHand {
		t.Fatalf("unexpected SignalReply: %+v", rep)
	}
}
