package domain

import (
	"slices"
	"testing"
)

func TestMatchInstallationModelWhateverTheDeclarationOrder(t *testing.T) {
	const (
		requesty   = "requesty/google/gemma-4-31b-it"
		openrouter = "openrouter/google/gemma-4-31b-it:free"
		kilo       = "kilo/google/gemma-4-31b-it"
	)
	cases := []struct {
		name     string
		declared []string
		asked    string
		want     string
	}{
		{"requesty alone", []string{requesty}, "requesty/gemma-4-31b-it", requesty},
		{"provider asked for, beside a free variant", []string{openrouter, requesty}, "requesty/gemma-4-31b-it", requesty},
		{"provider asked for, beside another provider", []string{kilo, requesty}, "requesty/gemma-4-31b-it", requesty},
		{"bare name, closest to the free variant", []string{openrouter, requesty}, "gemma-4-31b-it", requesty},
		{"bare name, equally close providers", []string{requesty, kilo}, "gemma-4-31b-it", kilo},
		{"exact name", []string{kilo, "gemma-4-31b-it"}, "gemma-4-31b-it", "gemma-4-31b-it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reversed := slices.Clone(c.declared)
			slices.Reverse(reversed)
			for _, ids := range [][]string{c.declared, reversed} {
				got, ok := matchModelIDInList(ids, c.asked)
				if !ok || got != c.want {
					t.Errorf("matchModelIDInList(%q, %q) = (%q, %v), want %q", ids, c.asked, got, ok, c.want)
				}
			}
		})
	}
}
