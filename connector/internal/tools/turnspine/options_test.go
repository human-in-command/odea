package turnspine

import (
	"testing"
	"time"
)

func TestNewCommandClosesStdin(t *testing.T) {
	t.Parallel()
	c, _, _ := newCommand([]string{"tool", "run"}, "/repo", []string{"A=B"}, "")
	if c.Stdin != nil {
		t.Fatalf("turn stdin must be closed (nil), got %T", c.Stdin)
	}
	if c.Dir != "/repo" || len(c.Env) != 1 || c.Env[0] != "A=B" {
		t.Fatalf("command = %+v", c)
	}
}

func TestBackoff(t *testing.T) {
	t.Parallel()
	cases := []struct {
		failures   int
		retryAfter time.Duration
		transient  bool
		want       time.Duration
	}{
		{1, 0, true, 5 * time.Second},
		{3, 0, true, 20 * time.Second},
		{8, 0, true, 10 * time.Minute},
		{1, 90 * time.Second, true, 90 * time.Second},
		{1, time.Hour, true, 5 * time.Minute},
		{1, 3 * time.Hour, false, 3 * time.Hour},
		{1, 48 * time.Hour, false, 24 * time.Hour},
		{1, 0, false, 30 * time.Second},
		{3, 0, false, 2 * time.Minute},
		{9, 0, false, 10 * time.Minute},
	}
	for _, c := range cases {
		if got := backoff(c.failures, c.retryAfter, c.transient); got != c.want {
			t.Fatalf("backoff(%d, %s, %v) = %s, want %s", c.failures, c.retryAfter, c.transient, got, c.want)
		}
	}
}
