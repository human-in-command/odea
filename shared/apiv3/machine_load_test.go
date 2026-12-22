package apiv3

import (
	"strings"
	"testing"
)

func TestValidMachineLoadGPUName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"plain", "NVIDIA GeForce RTX 4090", true},
		{"accents", "Carte graphique è", true},
		{"at the limit", strings.Repeat("g", MachineLoadGPUNameMaxLen), true},
		{"one over the limit", strings.Repeat("g", MachineLoadGPUNameMaxLen+1), false},
		{"counts characters, not bytes", strings.Repeat("é", MachineLoadGPUNameMaxLen), true},
		{"empty", "", false},
		{"newline", "GPU\nX", false},
		{"tab", "GPU\tX", false},
		{"nul", "GPU\x00", false},
		{"escape", "GPU\x1b[0m", false},
		{"invalid utf-8", "GPU\xff", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidMachineLoadGPUName(tc.in); got != tc.want {
				t.Fatalf("ValidMachineLoadGPUName(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidMachineLoadPercent(t *testing.T) {
	for _, tc := range []struct {
		p    float64
		want bool
	}{
		{0, true}, {100, true}, {42.5, true},
		{-0.1, false}, {100.1, false}, {nan(), false},
	} {
		if got := ValidMachineLoadPercent(tc.p); got != tc.want {
			t.Fatalf("ValidMachineLoadPercent(%v) = %v, want %v", tc.p, got, tc.want)
		}
	}
}

func TestMachineLoadStatesAreClosed(t *testing.T) {
	for _, s := range AllMachineLoadStates() {
		if !s.Valid() {
			t.Fatalf("%q listed but not valid", s)
		}
	}
	if MachineLoadState("unknown").Valid() {
		t.Fatal("unknown state reported valid")
	}
}

func TestUnreadPartMachineLoadIsNamed(t *testing.T) {
	if UnreadPartMachineLoad != "machine_load" {
		t.Fatalf("UnreadPartMachineLoad = %q", UnreadPartMachineLoad)
	}
}

// nan returns a NaN without importing math in every case above.
func nan() float64 {
	zero := 0.0
	return zero / zero
}
