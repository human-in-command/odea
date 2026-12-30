package apiv3

import (
	"slices"
	"testing"
)

func assertClosedList[T interface {
	~string
	Valid() bool
}](t *testing.T, got []T, want ...string) {
	t.Helper()
	names := make([]string, 0, len(got))
	for _, value := range got {
		if !value.Valid() {
			t.Errorf("%T %q is listed but not valid", value, value)
		}
		names = append(names, string(value))
	}
	if !slices.Equal(names, want) {
		t.Errorf("%T list = %v, want %v", got, names, want)
	}
	for _, unknown := range []T{"", "unlisted"} {
		if unknown.Valid() {
			t.Errorf("%T %q must not be valid", unknown, unknown)
		}
	}
}

func TestSubscriptionAccessClosedLists(t *testing.T) {
	t.Parallel()
	assertClosedList(t, AllAccessModes(), "login", "api_key", "local", "keyless")
	assertClosedList(t, AllCredentialCustodies(), "odea_managed", "external_tool", "none")
	assertClosedList(t, AllCredentialStates(), "absent", "unverified", "valid", "revoked_by_provider", "exhausted")
	assertClosedList(t, AllKeyDeliveryMechanisms(), "tool_managed", "per_process_env", "unsupported_shared_daemon", "unsupported_no_api_key")
	assertClosedList(t, AllAccessStates(), "ready", "missing", "expired", "refused", "exhausted", "offline", "unknown")
	assertClosedList(t, AllAccessSources(), "odea_secret", "tool_credentials", "env_var", "key_file", "local_endpoint", "keyless")
	assertClosedList(t, AllBindingOrigins(), "connector", "odea_managed")
	assertClosedList(t, AllAccessReasonCodes(), "credential_missing", "key_refused_by_provider", "credit_exhausted", "machine_not_allowed", "machine_offline", "no_injectable_tool", "local_credential_conflict", "login_missing", "login_expired", "login_refused", "local_endpoint_offline", "local_slots_full", "probe_transient_error")
}
