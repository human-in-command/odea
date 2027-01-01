package machine

import (
	"errors"
	"slices"
	"testing"

	"odea/shared/apiv3"
)

func TestLingerSources(t *testing.T) {
	t.Run("active", func(t *testing.T) {
		var gotArgs []string
		got := lingerSources{
			hasUserSystemd: func() bool { return true },
			uid:            "1000",
			ctl: func(args ...string) (string, error) {
				gotArgs = args
				return "Linger=yes\n", nil
			},
		}.read()
		if got != apiv3.LingerActive {
			t.Fatalf("got %q, want %q", got, apiv3.LingerActive)
		}
		if !slices.Equal(gotArgs, []string{"show-user", "1000", "-p", "Linger"}) {
			t.Fatalf("unexpected args %v", gotArgs)
		}
	})

	t.Run("inactive", func(t *testing.T) {
		got := lingerSources{
			hasUserSystemd: func() bool { return true },
			uid:            "1000",
			ctl:            func(args ...string) (string, error) { return "Linger=no", nil },
		}.read()
		if got != apiv3.LingerInactive {
			t.Fatalf("got %q, want %q", got, apiv3.LingerInactive)
		}
	})

	t.Run("not_applicable", func(t *testing.T) {
		called := false
		got := lingerSources{
			hasUserSystemd: func() bool { return false },
			uid:            "1000",
			ctl: func(args ...string) (string, error) {
				called = true
				return "Linger=no", nil
			},
		}.read()
		if got != apiv3.LingerNotApplicable || called {
			t.Fatalf("got %q (called=%v), want %q", got, called, apiv3.LingerNotApplicable)
		}
	})

	t.Run("unreadable", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			src  lingerSources
		}{
			{
				name: "command error",
				src: lingerSources{
					hasUserSystemd: func() bool { return true },
					uid:            "1000",
					ctl:            func(args ...string) (string, error) { return "", errors.New("bus down") },
				},
			},
			{
				name: "empty output",
				src: lingerSources{
					hasUserSystemd: func() bool { return true },
					uid:            "1000",
					ctl:            func(args ...string) (string, error) { return "", nil },
				},
			},
			{
				name: "unexpected value",
				src: lingerSources{
					hasUserSystemd: func() bool { return true },
					uid:            "1000",
					ctl:            func(args ...string) (string, error) { return "Linger=maybe", nil },
				},
			},
			{
				name: "missing uid",
				src: lingerSources{
					hasUserSystemd: func() bool { return true },
					ctl:            func(args ...string) (string, error) { return "Linger=no", nil },
				},
			},
		} {
			if got := tc.src.read(); got != "" {
				t.Fatalf("%s: got %q, want absent", tc.name, got)
			}
		}
	})
}
