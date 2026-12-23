package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

const (
	codeTestCurrent = "current code 1"
	codeTestNext    = "brand new code 2"
	codeTestIP      = "127.0.0.1"
)

type codeFakeRepo struct {
	authports.Sessions
	authports.Users
	factor   []byte
	upserts  int
	sessions map[string]domain.UISession
	// lockedFactor, when set, is what a transaction finds once it holds the row:
	// the code was replaced between its verification and the write.
	lockedFactor []byte
}

func (f *codeFakeRepo) LockCodeAuthFactor(context.Context, int64) ([]byte, error) {
	if f.lockedFactor != nil {
		return f.lockedFactor, nil
	}
	return f.factor, nil
}

func (f *codeFakeRepo) GetCodeAuthFactor(context.Context, int64) ([]byte, error) {
	return f.factor, nil
}

func (f *codeFakeRepo) UpsertCodeAuthFactor(_ context.Context, _ int64, data []byte) error {
	f.factor = data
	f.upserts++
	return nil
}

func (f *codeFakeRepo) CreateUISession(_ context.Context, s domain.UISession) error {
	f.sessions[s.TokenHash] = s
	return nil
}

func (f *codeFakeRepo) RecordUILogin(context.Context, *int64, bool, string, string, string, string) error {
	return nil
}

func (f *codeFakeRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return domain.User{ID: 1, Login: "alice", State: "active"}, nil
}

func (f *codeFakeRepo) KeepOnlyUISession(_ context.Context, userID int64, tokenHash string) error {
	for hash, s := range f.sessions {
		if s.UserID == userID && hash != tokenHash {
			delete(f.sessions, hash)
		}
	}
	return nil
}

func newCodeTestService(t *testing.T) (*Service, *codeFakeRepo) {
	t.Helper()
	factor, err := shared.HashPersonalCode(codeTestCurrent)
	if err != nil {
		t.Fatal(err)
	}
	repo := &codeFakeRepo{factor: factor, sessions: map[string]domain.UISession{}}
	for cookie, userID := range map[string]int64{"this-browser": 1, "other-browser": 1, "someone-else": 2} {
		repo.sessions[shared.SHA256Hex(cookie)] = domain.UISession{UserID: userID}
	}
	svc := NewService(passkeyFakeTx{}, Stores{Sessions: repo, Users: repo, CodeChange: repo},
		passkeyFakeClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)})
	return svc, repo
}

func changeCodeInput(current, next string) ChangeCodeInput {
	return ChangeCodeInput{
		UserID: 1, UserLogin: "alice", CookieToken: "this-browser",
		CurrentCode: current, NewCode: next, RemoteIP: codeTestIP,
	}
}

func assertNothingChanged(t *testing.T, repo *codeFakeRepo) {
	t.Helper()
	if repo.upserts != 0 || len(repo.sessions) != 3 {
		t.Fatalf("upserts = %d, sessions = %d, want 0 and 3", repo.upserts, len(repo.sessions))
	}
}

// assertNoCodeIn fails when a refusal quotes one of the codes that were sent.
func assertNoCodeIn(t *testing.T, err error, codes ...string) {
	t.Helper()
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected a refusal, got %v", err)
	}
	_, answer := domain.ToErrorResponse(err)
	text := err.Error() + ref.Why + ref.WhatToDo
	for _, p := range answer.Fields {
		text += p.Name + p.Problem
	}
	for _, code := range codes {
		if strings.Contains(text, code) {
			t.Fatalf("refusal quotes a code: %q", text)
		}
	}
}

func TestChangePersonalCode_WrongCurrentCodeCountsTowardTheLockout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, repo := newCodeTestService(t)

	for i := 1; i < loginMaxFailures; i++ {
		err := svc.ChangePersonalCode(ctx, changeCodeInput("not the code 9", codeTestNext))
		assertPasskeyRefusal(t, err, 403, apiv3.CodeWrongInterfaceCode)
		assertNoCodeIn(t, err, "not the code 9", codeTestNext)
	}
	err := svc.ChangePersonalCode(ctx, changeCodeInput("not the code 9", codeTestNext))
	assertPasskeyRefusal(t, err, 429, apiv3.CodeLocked)
	err = svc.ChangePersonalCode(ctx, changeCodeInput(codeTestCurrent, codeTestNext))
	assertPasskeyRefusal(t, err, 429, apiv3.CodeLocked)
	assertNothingChanged(t, repo)
}

func TestChangePersonalCode_RefusedNewCodeChangesNothing(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		next string
		code apiv3.RefusalCode
	}{
		"too short":            {"seven 7", apiv3.CodeCodeTooShort},
		"too long":             {strings.Repeat("x", 161), apiv3.CodeCodeTooShort},
		"same as current":      {codeTestCurrent, apiv3.CodeCodeUnchanged},
		"same once normalized": {"  " + codeTestCurrent + " ", apiv3.CodeCodeUnchanged},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, repo := newCodeTestService(t)
			err := svc.ChangePersonalCode(context.Background(), changeCodeInput(codeTestCurrent, tc.next))
			assertPasskeyRefusal(t, err, 422, tc.code)
			assertNoCodeIn(t, err, codeTestCurrent, strings.TrimSpace(tc.next))
			assertNothingChanged(t, repo)
		})
	}
}

func TestChangePersonalCode_ReplacesTheCodeAndClosesOtherSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, repo := newCodeTestService(t)

	if err := svc.ChangePersonalCode(ctx, changeCodeInput(codeTestCurrent, codeTestNext)); err != nil {
		t.Fatalf("change: %v", err)
	}
	for cookie, want := range map[string]bool{"this-browser": true, "other-browser": false, "someone-else": true} {
		if _, open := repo.sessions[shared.SHA256Hex(cookie)]; open != want {
			t.Errorf("%s open = %v, want %v", cookie, open, want)
		}
	}
	_, err := svc.Login(ctx, LoginInput{Login: "alice", Code: codeTestCurrent, RemoteIP: codeTestIP})
	assertPasskeyRefusal(t, err, 401, apiv3.CodeWrongInterfaceCode)
	if _, err := svc.Login(ctx, LoginInput{Login: "alice", Code: codeTestNext, RemoteIP: codeTestIP}); err != nil {
		t.Fatalf("sign in with the new code: %v", err)
	}
}

func TestCodeReplacedSinceItsVerificationOpensAndChangesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, repo := newCodeTestService(t)
	repo.lockedFactor = []byte(`{"replaced":true}`)

	_, err := svc.Login(ctx, LoginInput{Login: "alice", Code: codeTestCurrent, RemoteIP: codeTestIP})
	assertPasskeyRefusal(t, err, 401, apiv3.CodeWrongInterfaceCode)

	err = svc.ChangePersonalCode(ctx, changeCodeInput(codeTestCurrent, codeTestNext))
	assertPasskeyRefusal(t, err, 403, apiv3.CodeWrongInterfaceCode)
	assertNothingChanged(t, repo)
}
