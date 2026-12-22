package postgres

import (
	"reflect"
	"testing"
)

// A NULL messages.confidences column reads as absent: nil, no error, so the
// For You question omits the key.
func TestDecodeCardConfidencesNullIsAbsent(t *testing.T) {
	for _, raw := range [][]byte{nil, {}} {
		got, err := decodeCardConfidences(raw)
		if err != nil {
			t.Fatalf("decode %q: unexpected error %v", raw, err)
		}
		if got != nil {
			t.Fatalf("decode %q = %v, want nil (absent)", raw, got)
		}
	}
}

func TestDecodeCardConfidencesReadsTheArrayInOrder(t *testing.T) {
	got, err := decodeCardConfidences([]byte(`[62,25,3]`))
	if err != nil {
		t.Fatalf("decode: unexpected error %v", err)
	}
	if want := []int{62, 25, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("decode = %v, want %v", got, want)
	}
}

// The column is a JSON array of integers; anything else is an error, never a
// silently wrong figure.
func TestDecodeCardConfidencesRejectsOtherShapes(t *testing.T) {
	for _, raw := range []string{`{"a":1}`, `[1.5]`, `["62"]`} {
		if _, err := decodeCardConfidences([]byte(raw)); err == nil {
			t.Fatalf("decode %s: want an error", raw)
		}
	}
}
