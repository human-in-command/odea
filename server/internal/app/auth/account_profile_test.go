package auth

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const profileTestEmail = "alice@odea.example"

type profileFakeRepo struct {
	*codeFakeRepo
	user     domain.User
	others   map[string]int64
	updates  int
	conflict bool
}

func (f *profileFakeRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return f.user, nil
}

func (f *profileFakeRepo) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	if id, ok := f.others[strings.ToLower(email)]; ok {
		return domain.User{ID: id, Login: "bob", Email: email}, nil
	}
	if strings.EqualFold(email, f.user.Email) {
		return f.user, nil
	}
	return domain.User{}, domain.ErrNotFound
}

func (f *profileFakeRepo) UpdateUserProfile(_ context.Context, _ int64, name, email *string) (domain.User, error) {
	if f.conflict {
		return domain.User{}, fmt.Errorf("update user profile: %w", domain.ErrConflict)
	}
	f.updates++
	if name != nil {
		f.user.DisplayName = *name
	}
	if email != nil {
		f.user.Email = *email
	}
	return f.user, nil
}

func newProfileTestService(t *testing.T) (*Service, *profileFakeRepo) {
	t.Helper()
	factor, err := shared.HashPersonalCode(codeTestCurrent)
	if err != nil {
		t.Fatal(err)
	}
	codes := &codeFakeRepo{factor: factor, sessions: map[string]domain.UISession{}}
	codes.sessions[shared.SHA256Hex("this-browser")] = domain.UISession{UserID: 1}
	repo := &profileFakeRepo{
		codeFakeRepo: codes,
		user:         domain.User{ID: 1, Login: "alice", DisplayName: "Alice", Email: profileTestEmail, State: "active"},
		others:       map[string]int64{"bob@odea.example": 2},
	}
	svc := NewService(passkeyFakeTx{}, Stores{
		Users: repo, EmailAuth: repo, Sessions: repo, CodeChange: repo, PasskeySecurity: repo,
	}, passkeyFakeClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)})
	return svc, repo
}

func ptr(value string) *string { return &value }

func profileInput(name, email *string, code string) ProfileChangeInput {
	return ProfileChangeInput{
		UserID: 1, UserLogin: "alice", CookieToken: "this-browser",
		DisplayName: name, Email: email, CurrentCode: code, RemoteIP: codeTestIP,
	}
}

func TestChangeAccountProfile_NameOnlyNeedsNoCode(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)

	input := ProfileChangeInput{UserID: 1, UserLogin: "alice", DisplayName: ptr("  Carol Dana  ")}
	got, err := svc.ChangeAccountProfile(context.Background(), input)
	if err != nil {
		t.Fatalf("ChangeAccountProfile: %v", err)
	}
	if got.DisplayName != "Carol Dana" || got.Email != profileTestEmail {
		t.Fatalf("stored display name %q, email %q", got.DisplayName, got.Email)
	}
	if got.Login != "alice" || repo.user.Login != "alice" {
		t.Fatalf("login changed to %q", got.Login)
	}
	if repo.updates != 1 {
		t.Fatalf("updates = %d, want 1", repo.updates)
	}
}

func TestChangeAccountProfile_RefusesBadNameWithoutWriting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for _, tc := range []struct {
		name  string
		input ProfileChangeInput
		want  apiv3.RefusalCode
	}{
		{"nothing to change", ProfileChangeInput{UserID: 1}, apiv3.CodeInvalidField},
		{"blank name", profileInput(ptr("   "), nil, ""), apiv3.CodeInvalidField},
		{"name too long", profileInput(ptr(strings.Repeat("n", 101)), nil, ""), apiv3.CodeInvalidField},
	} {
		svc, repo := newProfileTestService(t)
		_, err := svc.ChangeAccountProfile(ctx, tc.input)
		assertPasskeyRefusal(t, err, 422, tc.want)
		if repo.updates != 0 {
			t.Errorf("%s: updates = %d, want 0", tc.name, repo.updates)
		}
	}
}

func TestChangeAccountProfile_UnchangedAddressNeedsNoCode(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)

	input := ProfileChangeInput{UserID: 1, UserLogin: "alice", Email: ptr("ALICE@odea.example")}
	if _, err := svc.ChangeAccountProfile(context.Background(), input); err != nil {
		t.Fatalf("ChangeAccountProfile: %v", err)
	}
	if repo.updates != 1 || repo.user.Email != profileTestEmail {
		t.Fatalf("updates = %d, email = %q", repo.updates, repo.user.Email)
	}
}

func TestChangeAccountProfile_EmailChangeRequiresBrowserAndCode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	next := ptr("alice.dana@odea.example")

	svc, repo := newProfileTestService(t)
	noCookie := profileInput(nil, next, codeTestCurrent)
	noCookie.CookieToken = ""
	_, err := svc.ChangeAccountProfile(ctx, noCookie)
	assertPasskeyRefusal(t, err, 403, apiv3.CodeNotOperator)

	svc, repo2 := newProfileTestService(t)
	_, err = svc.ChangeAccountProfile(ctx, profileInput(nil, next, ""))
	assertPasskeyRefusal(t, err, 422, apiv3.CodeInvalidField)

	svc, repo3 := newProfileTestService(t)
	_, err = svc.ChangeAccountProfile(ctx, profileInput(nil, next, "not the code 9"))
	assertPasskeyRefusal(t, err, 403, apiv3.CodeWrongInterfaceCode)
	assertNoCodeIn(t, err, "not the code 9", codeTestCurrent)

	for _, fake := range []*profileFakeRepo{repo, repo2, repo3} {
		if fake.updates != 0 || fake.user.Email != profileTestEmail {
			t.Fatalf("a refused e-mail change stored %q (updates %d)", fake.user.Email, fake.updates)
		}
	}
}

func TestChangeAccountProfile_EmailHeldByAnotherAccountIsRefused(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)

	_, err := svc.ChangeAccountProfile(context.Background(),
		profileInput(nil, ptr("BOB@odea.example"), codeTestCurrent))
	assertPasskeyRefusal(t, err, 409, apiv3.CodeAddressTaken)
	if repo.updates != 0 {
		t.Fatalf("updates = %d, want 0", repo.updates)
	}
}

func TestChangeAccountProfile_EmailChangeStoresNameAndAddress(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)

	got, err := svc.ChangeAccountProfile(context.Background(),
		profileInput(ptr("Carol Dana"), ptr("carol@odea.example"), codeTestCurrent))
	if err != nil {
		t.Fatalf("ChangeAccountProfile: %v", err)
	}
	if got.DisplayName != "Carol Dana" || got.Email != "carol@odea.example" || got.Login != "alice" {
		t.Fatalf("stored %+v", got)
	}
	if repo.updates != 1 {
		t.Fatalf("updates = %d, want 1", repo.updates)
	}
}

func TestChangeAccountProfile_CodeReplacedBeforeTheWriteIsRefused(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)
	other, err := shared.HashPersonalCode("code set meanwhile 2")
	if err != nil {
		t.Fatal(err)
	}
	repo.lockedFactor = other

	_, err = svc.ChangeAccountProfile(context.Background(),
		profileInput(nil, ptr("carol@odea.example"), codeTestCurrent))
	assertPasskeyRefusal(t, err, 403, apiv3.CodeWrongInterfaceCode)
	if repo.updates != 0 {
		t.Fatalf("updates = %d, want 0", repo.updates)
	}
}

func TestChangeAccountProfile_DuplicateAtTheWriteIsRefused(t *testing.T) {
	t.Parallel()
	svc, repo := newProfileTestService(t)
	repo.conflict = true

	_, err := svc.ChangeAccountProfile(context.Background(),
		profileInput(nil, ptr("carol@odea.example"), codeTestCurrent))
	assertPasskeyRefusal(t, err, 409, apiv3.CodeAddressTaken)
}

func TestChangeAccountProfile_AdministrationAccountMayRenameButNeverSetEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, repo := newProfileTestService(t)
	repo.user = domain.User{
		ID:            1,
		Login:         "admin-a",
		DisplayName:   "Admin",
		PlatformAdmin: true,
		Kind:          domain.AccountKindAdministration,
		State:         "active",
	}

	renamed, err := service.ChangeAccountProfile(ctx, ProfileChangeInput{
		UserID:      1,
		UserLogin:   "admin-a",
		DisplayName: ptr("  Platform Admin  "),
	})
	if err != nil {
		t.Fatalf("rename administration account: %v", err)
	}
	if renamed.DisplayName != "Platform Admin" || renamed.Email != "" || renamed.Kind != domain.AccountKindAdministration {
		t.Fatalf("stored %+v", renamed)
	}
	if repo.updates != 1 {
		t.Fatalf("updates = %d, want 1", repo.updates)
	}

	for _, attempt := range []struct {
		name  string
		input ProfileChangeInput
	}{
		{
			"email only",
			ProfileChangeInput{
				UserID: 1, UserLogin: "admin-a", CookieToken: "this-browser",
				Email: ptr("admin@odea.example"), CurrentCode: codeTestCurrent, RemoteIP: codeTestIP,
			},
		},
		{
			"name and email",
			ProfileChangeInput{
				UserID: 1, UserLogin: "admin-a", CookieToken: "this-browser",
				DisplayName: ptr("Should Not Save"), Email: ptr("admin@odea.example"),
				CurrentCode: codeTestCurrent, RemoteIP: codeTestIP,
			},
		},
		{
			"empty email",
			ProfileChangeInput{
				UserID: 1, UserLogin: "admin-a", CookieToken: "this-browser",
				Email: ptr(""), CurrentCode: codeTestCurrent, RemoteIP: codeTestIP,
			},
		},
	} {
		_, err := service.ChangeAccountProfile(ctx, attempt.input)
		assertPasskeyRefusal(t, err, 403, apiv3.CodeAdministrationAccount)
		if repo.updates != 1 || repo.user.Email != "" || repo.user.DisplayName != "Platform Admin" {
			t.Errorf("%s: wrote profile %+v (updates %d)", attempt.name, repo.user, repo.updates)
		}
	}
}
