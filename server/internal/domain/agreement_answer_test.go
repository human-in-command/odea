package domain

import (
	"strings"
	"testing"
)

func TestOnlyAPlainYesOrNoDecidesAnAgreement(t *testing.T) {
	for _, tc := range []struct {
		said, reason       string
		isRead, isAccepted bool
	}{
		{"yes", "", true, true},
		{"no", "Still in use.", true, false},
		{"no", strings.Repeat("é", 500), true, false},
		{"no", strings.Repeat("é", 501), false, false},
		{"oui", "fine with me", false, false},
		{"YES", "fine with me", false, false},
		{"", "fine with me", false, false},
	} {
		answer, refusal := ReadAgreementAnswer(tc.said, tc.reason)
		if (refusal == nil) != tc.isRead || answer.IsAccepted != tc.isAccepted {
			t.Errorf("%q gives %+v, %v", tc.said, answer.IsAccepted, refusal)
		}
	}
}
