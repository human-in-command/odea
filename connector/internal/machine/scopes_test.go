package machine

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestScopesPruneKeepsWhatIsUnknown(t *testing.T) {
	t.Parallel()
	names := []string{"a", "b"}
	if got := (Scopes{}).Prune(names); !reflect.DeepEqual(got, names) {
		t.Errorf("without systemd: %v", got)
	}
	unknown := Scopes{Live: func([]string) ([]string, error) { return nil, errors.New("no bus") }}
	if got := unknown.Prune(names); !reflect.DeepEqual(got, names) {
		t.Errorf("unreadable is not empty: %v", got)
	}
	one := Scopes{Live: func([]string) ([]string, error) { return []string{"b"}, nil }}
	if got := one.Prune(names); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("one emptied: %v", got)
	}
}

func TestScopesEndSaysWhatHappened(t *testing.T) {
	t.Parallel()
	if left, said := (Scopes{}).End([]string{"a"}); said != "" || len(left) != 1 {
		t.Errorf("without systemd: %v %q", left, said)
	}
	cases := []struct {
		name          string
		stopped, left []string
		err           error
		want          string // contained in what is said; "" says nothing
	}{
		{name: "already gone"},
		{name: "stopped", stopped: []string{"a"}, want: "leftover processes stopped (a)"},
		{name: "resists", left: []string{"a"}, want: "still alive (a)"},
		{name: "failure", left: []string{"a"}, err: errors.New("no bus"), want: "not stopped: no bus"},
	}
	for _, c := range cases {
		s := Scopes{Stop: func([]string) ([]string, []string, error) { return c.stopped, c.left, c.err }}
		left, said := s.End([]string{"a"})
		if !reflect.DeepEqual(left, c.left) || !strings.Contains(said, c.want) || (c.want == "") != (said == "") {
			t.Errorf("%s: left %v, said %q", c.name, left, said)
		}
	}
}

func TestRememberAndForgetScopes(t *testing.T) {
	t.Parallel()
	got := RememberScope(RememberScope(RememberScope(nil, "a"), "a"), "")
	if !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("remember: %v", got)
	}
	// "c" was recorded while "a" and "b" were being looked at: it stays.
	if got := ForgetScopes([]string{"a", "b", "c"}, []string{"a", "b"}, []string{"b"}); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Errorf("forget: %v", got)
	}
}
