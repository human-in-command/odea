package grammar

import (
	"reflect"
	"strings"
	"testing"
)

func TestLeadingGlobals(t *testing.T) {
	g := &Grammar{Global: []Opt{
		{Name: "json", Type: TypeFlag, Flags: []string{"--json"}},
		{Name: "session", Flags: []string{"-s", "--session"}},
	}}
	cases := []struct {
		argv, front, rest []string
	}{
		{[]string{"read", "--json"}, nil, []string{"read", "--json"}},
		{[]string{"--json", "-s", "ab", "read"}, []string{"--json", "-s", "ab"}, []string{"read"}},
		{[]string{"--session=ab", "read"}, []string{"--session=ab"}, []string{"read"}},
		{[]string{"-s"}, []string{"-s"}, []string{}},
	}
	for _, c := range cases {
		front, rest := g.leadingGlobals(c.argv)
		if !reflect.DeepEqual(front, c.front) || !reflect.DeepEqual(rest, c.rest) {
			t.Errorf("%q: %q / %q", c.argv, front, rest)
		}
	}
}

func TestStoreOption(t *testing.T) {
	values := Args{}
	text := ArgValue{kind: kindString, str: "x"}
	many := &Opt{Name: "tag", Multiple: true}
	for range 2 {
		if err := storeOption(values, many, text, "c", "--tag"); err != nil {
			t.Fatal(err)
		}
	}
	if got := values["tag"]; got.kind != kindList || len(got.list) != 2 {
		t.Errorf("repeatable: %+v", got)
	}
	flag := &Opt{Name: "all", Type: TypeFlag}
	for range 2 {
		if err := storeOption(values, flag, ArgValue{kind: kindBool, flag: true}, "c", "--all"); err != nil {
			t.Fatal("a flag may be repeated:", err)
		}
	}
	once := &Opt{Name: "to"}
	if err := storeOption(values, once, text, "c", "--to"); err != nil {
		t.Fatal(err)
	}
	if err := storeOption(values, once, text, "c", "--to"); err == nil || !strings.Contains(err.Error(), "--to given twice") {
		t.Errorf("given twice: %v", err)
	}
}

func TestCompleteOptions(t *testing.T) {
	cmd := &Command{Name: "c", Opts: []Opt{
		{Name: "tag", Multiple: true},
		{Name: "all", Type: TypeFlag},
		{Name: "to", Flags: []string{"--to"}},
	}}
	args := Args{}
	if err := completeOptions(cmd, Args{}, args); err != nil {
		t.Fatal(err)
	}
	want := Args{"tag": {kind: kindList}, "all": {kind: kindBool}, "to": {}}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("defaults: %+v", args)
	}
	cmd.Opts[2].Required = true
	if err := completeOptions(cmd, Args{}, Args{}); err == nil || !strings.Contains(err.Error(), "--to <") {
		t.Errorf("required: %v", err)
	}
}
