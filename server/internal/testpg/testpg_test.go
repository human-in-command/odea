package testpg

import (
	"fmt"
	"testing"
)

type spyInfraTB struct {
	skipped bool
	fataled bool
	msg     string
}

func (s *spyInfraTB) Helper() {}

func (s *spyInfraTB) Skipf(format string, args ...any) {
	s.skipped = true
	s.msg = fmt.Sprintf(format, args...)
}

func (s *spyInfraTB) Fatalf(format string, args ...any) {
	s.fataled = true
	s.msg = fmt.Sprintf(format, args...)
}

func TestSkipOrFatal(t *testing.T) {
	t.Run("CI unset skips", func(t *testing.T) {
		t.Setenv("CI", "")
		spy := &spyInfraTB{}
		skipOrFatal(spy, "docker missing: %s", "not found")
		if !spy.skipped || spy.fataled {
			t.Fatalf("got skipped=%v fataled=%v, want skipped=true fataled=false", spy.skipped, spy.fataled)
		}
		if spy.msg != "docker missing: not found" {
			t.Fatalf("msg = %q, want %q", spy.msg, "docker missing: not found")
		}
	})

	t.Run("CI whitespace skips", func(t *testing.T) {
		t.Setenv("CI", "   ")
		spy := &spyInfraTB{}
		skipOrFatal(spy, "docker unavailable")
		if !spy.skipped || spy.fataled {
			t.Fatalf("got skipped=%v fataled=%v, want skipped=true fataled=false", spy.skipped, spy.fataled)
		}
	})

	for _, val := range []string{"true", "1"} {
		t.Run("CI="+val+" fatals", func(t *testing.T) {
			t.Setenv("CI", val)
			spy := &spyInfraTB{}
			skipOrFatal(spy, "docker unavailable: %d", 500)
			if spy.skipped || !spy.fataled {
				t.Fatalf("got skipped=%v fataled=%v, want skipped=false fataled=true", spy.skipped, spy.fataled)
			}
			if spy.msg != "docker unavailable: 500" {
				t.Fatalf("msg = %q, want %q", spy.msg, "docker unavailable: 500")
			}
		})
	}
}

func TestLastNonEmptyLine(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "whitespace", in: "  \n\t\n ", want: ""},
		{name: "single line", in: "abc123\n", want: "abc123"},
		{name: "multiline with trailing blanks", in: "warning line\nabc123def456  \n\n", want: "abc123def456"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LastNonEmptyLine(tc.in); got != tc.want {
				t.Fatalf("LastNonEmptyLine(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNewDatabaseOptOutSkipInCI(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv("ODEA_TEST_PG_SKIP", "1")
	t.Run("opt-out skips even when CI is set", func(t *testing.T) {
		NewDatabase(t)
		t.Fatal("expected NewDatabase to skip when ODEA_TEST_PG_SKIP=1")
	})
	t.Run("NewDatabaseBeforeMigration opt-out skips even when CI is set", func(t *testing.T) {
		NewDatabaseBeforeMigration(t, "000050_")
		t.Fatal("expected NewDatabaseBeforeMigration to skip when ODEA_TEST_PG_SKIP=1")
	})
}
