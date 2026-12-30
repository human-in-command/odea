package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestValidateLogin(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, raw, want string
		ok              bool
	}{
		{"plain", "emma", "emma", true},
		{"digits and hyphen", "a1-b2", "a1-b2", true},
		{"capitals and outer spaces", "  Emma ", "emma", true},
		{"shortest", "ab", "ab", true},
		{"longest", strings.Repeat("a", 63), strings.Repeat("a", 63), true},
		{"one character", "a", "", false},
		{"too long", strings.Repeat("a", 64), "", false},
		{"empty", "   ", "", false},
		{"accent", "zoé", "", false},
		{"inner space", "emma moreau", "", false},
		{"dot", "emma.moreau", "", false},
		{"underscore", "emma_m", "", false},
		{"at sign", "emma@odea", "", false},
		{"leading hyphen", "-emma", "", false},
		{"trailing hyphen", "emma-", "emma-", true},
	} {
		got, refusal := ValidateLogin(tc.raw)
		if (refusal == nil) != tc.ok || got != tc.want {
			t.Errorf("%s: ValidateLogin(%q) = %q, %v", tc.name, tc.raw, got, refusal)
		}
		if refusal != nil && refusal.Code != apiv3.CodeInvalidField {
			t.Errorf("%s: code = %q", tc.name, refusal.Code)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	t.Parallel()

	longest := strings.Repeat("a", 242) + "@example.com"
	for _, tc := range []struct {
		name, raw, want string
		ok              bool
	}{
		{"plain", "emma@example.com", "emma@example.com", true},
		{"capitals and outer spaces", " Emma@Example.COM ", "emma@example.com", true},
		{"accent", "zoé@example.com", "zoé@example.com", true},
		{"longest", longest, longest, true},
		{"too long", "a" + longest, "", false},
		{"empty", "  ", "", false},
		{"no at sign", "emma.example.com", "", false},
		{"no local part", "@example.com", "", false},
		{"no domain", "emma@", "", false},
		{"dotless domain", "emma@localhost", "", false},
		{"empty label", "emma@example..com", "", false},
		{"trailing dot", "emma@example.com.", "", false},
		{"two at signs", "emma@@example.com", "", false},
		{"inner space", "emma m@example.com", "", false},
		{"no-break space", "emma\u00a0m@example.com", "", false},
	} {
		got, refusal := ValidateEmail(tc.raw)
		if (refusal == nil) != tc.ok || got != tc.want {
			t.Errorf("%s: ValidateEmail(%q) = %q, %v", tc.name, tc.raw, got, refusal)
		}
		if refusal != nil && refusal.Code != apiv3.CodeInvalidField {
			t.Errorf("%s: code = %q", tc.name, refusal.Code)
		}
	}
}

func TestValidatePersonalCode(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, code string
		ok         bool
	}{
		{"7", strings.Repeat("a", 7), false},
		{"8", strings.Repeat("a", 8), true},
		{"160", strings.Repeat("a", 160), true},
		{"161", strings.Repeat("a", 161), false},
		{"7 accented", strings.Repeat("é", 7), false},
		{"8 accented", strings.Repeat("é", 8), true},
		{"160 accented", strings.Repeat("é", 160), true},
		{"161 accented", strings.Repeat("é", 161), false},
		{"inner spaces and capitals", "Ab Cd Ef", true},
	} {
		refusal := ValidatePersonalCode(tc.code)
		if (refusal == nil) != tc.ok {
			t.Errorf("%s: ValidatePersonalCode = %v", tc.name, refusal)
		}
		if refusal != nil && refusal.Code != apiv3.CodeCodeTooShort {
			t.Errorf("%s: code = %q", tc.name, refusal.Code)
		}
	}
}

func TestValidateDisplayName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, raw, want string
		ok              bool
	}{
		{"plain", "Carol Dana", "Carol Dana", true},
		{"outer spaces are trimmed", "  Carol  ", "Carol", true},
		{"one character", "E", "E", true},
		{"longest", strings.Repeat("a", 100), strings.Repeat("a", 100), true},
		{"longest accented", strings.Repeat("é", 100), strings.Repeat("é", 100), true},
		{"too long", strings.Repeat("a", 101), "", false},
		{"too long accented", strings.Repeat("é", 101), "", false},
		{"empty", "", "", false},
		{"blank", "   ", "", false},
	} {
		got, refusal := ValidateDisplayName(tc.raw)
		if (refusal == nil) != tc.ok {
			t.Errorf("%s: ValidateDisplayName refusal = %v", tc.name, refusal)
			continue
		}
		if refusal != nil {
			if refusal.Code != apiv3.CodeInvalidField {
				t.Errorf("%s: code = %q", tc.name, refusal.Code)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
