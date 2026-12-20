package apiv3

import (
	"encoding/json"
	"testing"
)

func TestMeasureState(t *testing.T) {
	t.Parallel()

	if len(AllMeasureStates()) != 2 {
		t.Fatalf("expected 2 measure states, got %v", AllMeasureStates())
	}
	if MeasureStateOf(true) != MeasureMeasured {
		t.Fatalf("MeasureStateOf(true) = %q, want %q", MeasureStateOf(true), MeasureMeasured)
	}
	if MeasureStateOf(false) != MeasureNotReported {
		t.Fatalf("MeasureStateOf(false) = %q, want %q", MeasureStateOf(false), MeasureNotReported)
	}
	if got, err := ParseMeasureState(" MEASURED "); err != nil || got != MeasureMeasured {
		t.Fatalf("ParseMeasureState(MEASURED) = %q, %v", got, err)
	}
	if got, err := ParseMeasureState("not_reported"); err != nil || got != MeasureNotReported {
		t.Fatalf("ParseMeasureState(not_reported) = %q, %v", got, err)
	}
	if _, err := ParseMeasureState("unknown"); err == nil {
		t.Fatal("expected error for unknown measure state")
	}
}

func TestActivityTokensJSONDistinguishesOmittedFromZero(t *testing.T) {
	t.Parallel()

	var omitted ActivityTokens
	if err := json.Unmarshal([]byte(`{"input":100,"output":20,"cache_read":300}`), &omitted); err != nil {
		t.Fatalf("unmarshal omitted: %v", err)
	}
	if omitted.CacheWrite != nil || omitted.Requests != nil {
		t.Fatalf("expected nil CacheWrite and Requests when omitted, got %+v", omitted)
	}

	var legacyZero ActivityTokens
	if err := json.Unmarshal([]byte(`{"input":100,"output":20,"cache_read":300,"cache_write":0,"requests":0}`), &legacyZero); err != nil {
		t.Fatalf("unmarshal explicit zero: %v", err)
	}
	if legacyZero.CacheWrite == nil || *legacyZero.CacheWrite != 0 {
		t.Fatalf("expected non-nil CacheWrite=0, got %v", legacyZero.CacheWrite)
	}
	if legacyZero.Requests == nil || *legacyZero.Requests != 0 {
		t.Fatalf("expected non-nil Requests=0, got %v", legacyZero.Requests)
	}
}
