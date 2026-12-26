package turnspine

import (
	"slices"
	"testing"
)

func TestIdentitySetsAndOmitsSessionProof(t *testing.T) {
	t.Parallel()
	c := NewCore[*recConv]("pi", nil, nil, nil)
	cv := &recConv{Record: NewRecord("pi-1-1", "pi-1-1", "/repo", "", "", "")}
	cv.SetSpineSID(42)
	cv.SetSpineCode("dalor")

	gotWithout := Identity(&c, cv)
	if slices.Contains(gotWithout, [2]string{"ODEA_SESSION_PROOF", ""}) {
		t.Fatalf("unexpected empty proof: %v", gotWithout)
	}
	for _, kv := range gotWithout {
		if kv[0] == "ODEA_SESSION_PROOF" {
			t.Fatalf("unexpected ODEA_SESSION_PROOF when nil reader: %v", gotWithout)
		}
	}

	c.WireSessionProof(func(tool, key string, sid int64) string {
		if tool == "pi" && key == "pi-1-1" && sid == 42 {
			return "proof-turnspine-1"
		}
		return ""
	})
	gotWith := Identity(&c, cv)
	if !slices.Contains(gotWith, [2]string{"ODEA_SESSION_PROOF", "proof-turnspine-1"}) {
		t.Fatalf("missing ODEA_SESSION_PROOF: %v", gotWith)
	}

	cvOther := &recConv{Record: NewRecord("pi-1-2", "pi-1-2", "/repo", "", "", "")}
	cvOther.SetSpineSID(43)
	for _, kv := range Identity(&c, cvOther) {
		if kv[0] == "ODEA_SESSION_PROOF" {
			t.Fatalf("unexpected ODEA_SESSION_PROOF for missing entry: %v", kv)
		}
	}
}
