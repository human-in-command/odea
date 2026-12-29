package machine

import (
	"testing"
	"time"
)

func TestParseWatchdogInterval(t *testing.T) {
	cases := []struct {
		name    string
		usecRaw string
		pidRaw  string
		pid     int
		want    time.Duration
	}{
		{"unset", "", "", 100, 0},
		{"whitespace", "   ", "", 100, 0},
		{"invalid", "abc", "", 100, 0},
		{"zero", "0", "", 100, 0},
		{"negative", "-10", "", 100, 0},
		{"120s", "120000000", "", 100, 60 * time.Second},
		{"matching pid", "2000000", "42", 42, time.Second},
		{"other pid", "2000000", "43", 42, 0},
		{"invalid pid", "2000000", "bad", 42, 0},
		{"1 usec", "1", "", 100, 500 * time.Nanosecond},
	}
	for _, tc := range cases {
		if got := parseWatchdogInterval(tc.usecRaw, tc.pidRaw, tc.pid); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
