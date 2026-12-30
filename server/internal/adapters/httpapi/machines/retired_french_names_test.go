package machines

import "testing"

func TestInstallationCodeDefectDocumentedName(t *testing.T) {
	ref := malformedInstallationCodeRefusal("12 characters instead of 16")
	if got := ref.Details["defect"]; got != "12 characters instead of 16" {
		t.Fatalf("defect: got %v", got)
	}
	if _, ok := ref.Details["defaut"]; ok {
		t.Fatal("defaut must no longer be written")
	}
}
