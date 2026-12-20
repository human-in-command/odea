package apiv3

import "testing"

func TestSessionStateClosedList(t *testing.T) {
	t.Parallel()
	all := AllSessionStates()
	if len(all) == 0 {
		t.Fatal("AllSessionStates returned empty")
	}
	for _, st := range all {
		if !st.Valid() {
			t.Errorf("SessionState(%q).Valid() = false", st)
		}
	}
	if SessionState("unknown").Valid() {
		t.Error("expected unknown SessionState to be invalid")
	}
}

func TestPulseScopeClosedList(t *testing.T) {
	t.Parallel()
	for _, sc := range AllPulseScopes() {
		if !sc.Valid() {
			t.Errorf("PulseScope(%q).Valid() = false", sc)
		}
		if parsed, ok := ParsePulseScope(" " + string(sc) + " "); !ok || parsed != sc {
			t.Errorf("ParsePulseScope(%q) = (%q, %v)", sc, parsed, ok)
		}
	}
	if _, ok := ParsePulseScope("invalid"); ok {
		t.Error("expected invalid PulseScope to be rejected")
	}
}
