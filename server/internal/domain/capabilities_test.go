package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestDecodeCapabilities(t *testing.T) {
	t.Parallel()
	caps, unknown := apiv3.DecodeCapabilities([]byte(`{"plan":"Max","models":7,"presentes":{},"mystery":1}`))
	if unknown != 2 || caps.Plan != "Max" || caps.Present != nil {
		t.Fatalf("caps = %+v, unknown = %d; want the plan read and 2 unknown keys", caps, unknown)
	}
	for _, raw := range []string{``, `null`, `[1]`, `"x"`, `{`} {
		if _, n := apiv3.DecodeCapabilities([]byte(raw)); n != 0 {
			t.Errorf("%q: unknown = %d, want 0", raw, n)
		}
	}
}

func TestReadAccountMachine(t *testing.T) {
	t.Parallel()
	if _, ok := ReadAccountMachine([]byte(`"x"`)); ok {
		t.Fatal("a text is not a machine entry")
	}
	if m, ok := ReadAccountMachine([]byte(`{"key":"k","state":3}`)); !ok || m.Key != "k" || m.State != "" {
		t.Fatalf("machine = %+v, %v", m, ok)
	}
}
