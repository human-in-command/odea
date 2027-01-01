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

func TestDecodeCapabilitiesReadsScopes(t *testing.T) {
	caps, unknown := apiv3.DecodeCapabilities([]byte(`{"scopes":{"state":"ok","items":[]}}`))
	if unknown != 0 || caps.Scopes == nil || caps.Scopes.State != apiv3.ScopesStateOK {
		t.Fatalf("caps = %+v, unknown = %d; want the declared scopes read", caps, unknown)
	}
}

func TestDecodeCapabilitiesReadsLinger(t *testing.T) {
	caps, unknown := apiv3.DecodeCapabilities([]byte(`{"linger":"inactive"}`))
	if unknown != 0 || caps.Linger != apiv3.LingerInactive {
		t.Fatalf("caps = %+v, unknown = %d; want linger read", caps, unknown)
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

func TestStoredKeysMatchCase(t *testing.T) {
	t.Parallel()
	caps, unknown := apiv3.DecodeCapabilities([]byte(`{"Roots":["/x"],"host":{"Tool":"t"},"connector":{"Version":"1"},"backoff":{"Until":"u","n":2}}`))
	if unknown != 1 || caps.Roots != nil || caps.Host.Tool != "" || caps.Connector.Version != "" || caps.Backoff.Until != "" || caps.Backoff.N != 2 {
		t.Fatalf("caps = %+v, unknown = %d; a key in another case is read by no field", caps, unknown)
	}
	if m, ok := ReadAccountMachine([]byte(`{"Key":"k"}`)); !ok || m.Key != "" {
		t.Fatalf("machine = %+v, %v", m, ok)
	}
	if repo, _ := apiv3.DecodeStoredRepository([]byte(`{"Path":"/p","name":"n"}`)); repo.Path != "" || repo.Name != "n" {
		t.Fatalf("repository = %+v", repo)
	}
}
