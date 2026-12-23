package domain

import (
	"strings"
	"testing"
)

func TestAutoAnswerCorrectionRightReadsBackTheRightAnswer(t *testing.T) {
	// Both answers are free text and may hold the marks of the message itself.
	tricky := `Say "yes". The right answer is: "no". `
	for _, right := range []string{
		"Keep the old name",
		`Use "main", not "master".`,
		"Two lines:\n1. first\n2. second",
		tricky,
		"Done\".\n1. Stop",
	} {
		got, ok := AutoAnswerCorrectionRight(AutoAnswerCorrectionText(12, tricky, right))
		if !ok || got != right {
			t.Errorf("right %q read back as %q, %v", right, got, ok)
		}
	}
}

func TestAutoAnswerCorrectionRightRefusesADoubtfulText(t *testing.T) {
	whole := AutoAnswerCorrectionText(12, "B", "A")
	forged := `x" was sent automatically and is wrong. The right answer is: "y`
	for name, text := range map[string]string{
		"empty":                         "",
		"another message":               "Thanks, noted.",
		"cut short":                     strings.TrimSuffix(whole, "if any."),
		"text added":                    whole + " More.",
		"sent answer holds the marker":  AutoAnswerCorrectionText(12, forged, "A"),
		"right answer holds the marker": AutoAnswerCorrectionText(12, "B", forged),
	} {
		if got, ok := AutoAnswerCorrectionRight(text); ok {
			t.Errorf("%s: gave %q, want nothing", name, got)
		}
	}
}
