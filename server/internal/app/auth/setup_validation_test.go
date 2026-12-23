package auth

import (
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestSetupInputPersonalCode(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, code string
		ok         bool
	}{
		{"blank", strings.Repeat(" ", 8), false},
		{"7 between spaces", "  " + strings.Repeat("a", 7) + "  ", false},
		{"8 between spaces", "  " + strings.Repeat("a", 8) + "  ", true},
		{"7 accented", strings.Repeat("é", 7), false},
		{"7 decomposed accents", strings.Repeat("e\u0301", 7), false},
		{"8 accented", strings.Repeat("é", 8), true},
		{"160 accented", strings.Repeat("é", 160), true},
		{"161", strings.Repeat("a", 161), false},
	} {
		_, _, _, _, err := validateSetupInput(SetupInput{Login: "owner", Email: "owner@example.com", PersonalCode: tc.code})
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if err != nil && refusalCode(err) != apiv3.CodeCodeTooShort {
			t.Errorf("%s: code = %q", tc.name, refusalCode(err))
		}
	}
}

func TestSetupInputLoginAndEmail(t *testing.T) {
	t.Parallel()

	const code = "correct-horse-battery"
	login, email, _, _, err := validateSetupInput(SetupInput{Login: " Owner ", Email: " Owner@Example.com ", PersonalCode: code})
	if err != nil || login != "owner" || email != "owner@example.com" {
		t.Fatalf("got %q, %q, %v", login, email, err)
	}
	for _, in := range []SetupInput{
		{Login: "zoé", Email: "owner@example.com", PersonalCode: code},
		{Login: "owner", Email: "owner@localhost", PersonalCode: code},
	} {
		if _, _, _, _, err := validateSetupInput(in); refusalCode(err) != apiv3.CodeInvalidField {
			t.Errorf("%q %q: err = %v", in.Login, in.Email, err)
		}
	}
}

func refusalCode(err error) apiv3.RefusalCode {
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		return ""
	}
	return ref.Code
}
