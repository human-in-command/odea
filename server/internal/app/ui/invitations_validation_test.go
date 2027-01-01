package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func acceptForTest(in UIAcceptInvitationInput, isHTTPS bool, invited ...string) (UIAcceptInvitationResult, error) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &stubUIInvitationsRepo{
		statusRow: uiports.InvitationStatusRow{OrganizationState: "active", ExpiresAt: now.Add(time.Hour)},
		lockedInv: uiports.LockedInvitationRow{ID: 1, OrganizationID: 2, OrganizationState: "active", Role: "member", ExpiresAt: now.Add(time.Hour)},
	}
	if len(invited) > 0 {
		repo.lockedInv.Email = &invited[0]
	}
	in.Code, in.IsHTTPS = "0123-4567-89AB-CDEF", isHTTPS
	return NewService(Stores{Invitations: repo}, ports.NewFakeClock(now), "test").AcceptInvitation(context.Background(), in)
}

func TestAcceptInvitationPersonalCode(t *testing.T) {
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
		_, err := acceptForTest(UIAcceptInvitationInput{PersonalCode: &tc.code}, false)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: err = %v", tc.name, err)
			}
			continue
		}
		assertInvitationRefusal(t, err, 422, apiv3.CodeInvalidField)
	}
}

func TestAcceptInvitationLoginAndEmail(t *testing.T) {
	t.Parallel()

	code, login := "correct-horse-battery", " Emma "
	res, err := acceptForTest(UIAcceptInvitationInput{Login: &login, PersonalCode: &code}, false, " Emma@Example.com ")
	if err != nil || res.Login != "emma" || res.Email != "emma@example.com" {
		t.Fatalf("got %q, %q, %v", res.Login, res.Email, err)
	}
	badLogin := "zoé"
	_, err = acceptForTest(UIAcceptInvitationInput{Login: &badLogin, PersonalCode: &code}, false)
	assertInvitationRefusal(t, err, 422, apiv3.CodeInvalidField)
	_, err = acceptForTest(UIAcceptInvitationInput{PersonalCode: &code}, false, "emma@localhost")
	assertInvitationRefusal(t, err, 409, apiv3.CodeInvitationWithoutAddress)
}

func TestAcceptInvitationSessionDuration(t *testing.T) {
	t.Parallel()

	code := "correct-horse-battery"
	for isHTTPS, want := range map[bool]time.Duration{false: domain.BrowserSessionTTL, true: 7 * 24 * time.Hour} {
		res, err := acceptForTest(UIAcceptInvitationInput{PersonalCode: &code}, isHTTPS)
		if err != nil || res.SessionTTLSeconds != int(want.Seconds()) {
			t.Errorf("https=%v: ttl = %d s, err = %v", isHTTPS, res.SessionTTLSeconds, err)
		}
	}
}

func TestCreateInvitationEmail(t *testing.T) {
	t.Parallel()

	bad := "emma@localhost"
	_, _, _, err := validateCreateInvitationFields(UICreateInvitationInput{Role: "member", Email: &bad})
	assertInvitationRefusal(t, err, 422, apiv3.CodeInvalidField)
}
