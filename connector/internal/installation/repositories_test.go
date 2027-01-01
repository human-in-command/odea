package installation

import (
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/connector"
)

func TestRepositoryItems(t *testing.T) {
	claude := func(p string) bool { return p == "/h/a" }
	els := RepositoryItems([]string{"/h/a", "/h/b", "/h/a"}, nil, claude)
	if len(els) != 2 {
		t.Fatalf("%+v", els)
	}
	a, b := els[0], els[1]
	if a.ID != "depot:0" || a.Kind != KindRepository || a.Key != "/h/a" || !a.Checked || !strings.Contains(a.Detail, "Claude Code") {
		t.Fatalf("%+v", a)
	}
	if b.Key != "/h/b" || b.Checked || b.Detail != "" {
		t.Fatalf("%+v", b)
	}
	choices := connector.Choices{"repositories": {"/h/a": "excluded", `c:\src\w`: "confirmed"}}
	els = RepositoryItems([]string{"/h/a", "/h/b", `C:\Src\W`}, choices, claude)
	var checkedList []bool
	for _, e := range els {
		checkedList = append(checkedList, e.Checked)
	}
	if !reflect.DeepEqual(checkedList, []bool{false, false, true}) || els[2].Key != `c:\src\w` || els[2].Label != `C:\Src\W` {
		t.Fatalf("%+v", els)
	}
}

func TestRepositoryChoicesBody(t *testing.T) {
	d := &Detection{Items: RepositoryItems([]string{"/h/a", "/h/b"}, nil, func(p string) bool { return p == "/h/a" })}
	body := ChoicesBody(d, DefaultDecisions(d))
	if !reflect.DeepEqual(body["repositories"], map[string]string{"/h/a": "confirmed"}) {
		t.Fatalf("%v", body)
	}
	if d.Approved = newlyApproved(d.Items); !reflect.DeepEqual(d.Approved, []string{"/h/a"}) {
		t.Fatalf("%v", d.Approved)
	}
	l := List(d, DefaultDecisions(d))
	if !strings.Contains(l, "1 project(s) already approved in Claude Code") || strings.Contains(l, "/h/b") || strings.Contains(l, "[x]") {
		t.Fatalf("list:\n%s", l)
	}
	already := connector.Choices{"repositories": {"/h/a": "confirmed"}}
	if n := newlyApproved(RepositoryItems([]string{"/h/a"}, already, func(string) bool { return true })); n != nil {
		t.Fatalf("already approved in Odea, nothing new: %v", n)
	}
}

func TestRootTrustAtInstall(t *testing.T) {
	choices := connector.Choices{"roots": {"/h": "confirmed"}, "trusted_roots": {"/h": "confirmed"},
		"repositories": {"/h/non": "excluded"}}
	opts := RootTrustItems([]string{"/h", "/x"}, choices)
	if len(opts) != 2 || opts[0].ID != "racine_confiance:0" || opts[0].Kind != KindTrustedRoot ||
		opts[0].Key != "/h" || !opts[0].Checked || opts[1].Checked {
		t.Fatalf("%+v", opts)
	}
	deps := RepositoryItems([]string{"/h/a", "/h/non", "/x/b"}, choices, nil)
	if !deps[0].Checked || !strings.Contains(deps[0].Detail, "/h") || deps[1].Checked || deps[2].Checked {
		t.Fatalf("%+v", deps)
	}
	d := &Detection{Items: append(opts, deps...)}
	dc := DefaultDecisions(d)
	body := ChoicesBody(d, dc)
	if !reflect.DeepEqual(body["trusted_roots"], map[string]string{"/h": "confirmed", "/x": "excluded"}) {
		t.Fatalf("%v", body)
	}
	if len(body["repositories"]) != 0 {
		t.Fatalf("%v", body["repositories"])
	}
	dc.Checked[deps[0].ID], dc.Checked[deps[2].ID] = false, true
	body = ChoicesBody(d, dc)
	if !reflect.DeepEqual(body["repositories"], map[string]string{"/h/a": "excluded", "/x/b": "confirmed"}) {
		t.Fatalf("%v", body["repositories"])
	}
}
