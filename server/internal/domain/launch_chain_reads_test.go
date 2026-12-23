package domain

import (
	"reflect"
	"testing"
)

// The retry chain tolerates a bad value entry by entry: losing a whole list would
// launch again on an account already tried (#1790).
func TestLaunchChainReadsTolerateBadValues(t *testing.T) {
	tried := TriedOfParams([]byte(`{"tried":[{"account":1,"model":"a"},"junk",{"account":"x"},{"account":2,"model":5},{"account":3.5},{"account":0},null]}`))
	if want := []TriedAttempt{{Account: 1, Model: "a"}, {Account: 2}, {Account: 3}}; !reflect.DeepEqual(tried, want) {
		t.Errorf("tried = %+v, want %+v", tried, want)
	}
	refusals := RefusalsOfParams([]byte(`{"refusals":[{"provider":"p","cause":"c"},7,{"provider":5,"label":"l","cause":false},{"cause":"alone"},{"provider":"q"}]}`))
	if want := []RefusalEntry{{Provider: "p", Cause: "c"}, {Label: "l"}, {Provider: "q"}}; !reflect.DeepEqual(refusals, want) {
		t.Errorf("refusals = %+v, want %+v", refusals, want)
	}
	for _, params := range []string{``, `null`, `[]`, `{`, `{"tried":{},"refusals":"x"}`} {
		if got := TriedOfParams([]byte(params)); got != nil {
			t.Errorf("tried of %q = %+v, want nil", params, got)
		}
		if got := RefusalsOfParams([]byte(params)); got != nil {
			t.Errorf("refusals of %q = %+v, want nil", params, got)
		}
	}
	if tool, model := ParamsToolModel([]byte(`{"tool":5,"model":"x"}`)); tool != "" || model != "x" {
		t.Errorf("tool, model = %q, %q, want \"\", \"x\"", tool, model)
	}
	for _, params := range []string{``, `{"choice":5}`, `{"choice":null}`, `[]`} {
		if got := ChoiceOfParams([]byte(params)); got != ChoiceRequester {
			t.Errorf("choice of %q = %q, want requester", params, got)
		}
	}
	if got := ChoiceOfParams([]byte(`{"choice":"odea","tool":{}}`)); got != ChoiceOdea {
		t.Errorf("choice = %q, want odea", got)
	}
}
