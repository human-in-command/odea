package auth

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type presentationMachines struct {
	authports.MachineTokenStore
}

func (presentationMachines) GetMachineByTokenHash(context.Context, string) (domain.Machine, domain.MachineToken, domain.User, error) {
	return domain.Machine{ID: 3, Name: "workstation"}, domain.MachineToken{ID: 4}, domain.User{ID: 5, State: "active"}, nil
}

func (presentationMachines) TouchMachineToken(context.Context, int64, string, time.Time) error {
	return nil
}

type presentationSessions struct {
	sessionRefStubRepo
	touched []int64
}

func (r *presentationSessions) TouchSession(_ context.Context, id int64, _ time.Time) error {
	r.touched = append(r.touched, id)
	return nil
}

func testSecret(t *testing.T, fill byte) apiv3.SessionSecret {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{fill}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func presentationService(sessions ...domain.SessionDetail) (*Service, *presentationSessions) {
	repo := &presentationSessions{sessionRefStubRepo: sessionRefStubRepo{
		byCode: map[string]domain.SessionDetail{}, byID: map[int64]domain.SessionDetail{},
	}}
	for _, s := range sessions {
		repo.byCode[s.Code], repo.byID[s.ID] = s, s
	}
	clock := fixedAuthClock{now: time.Unix(1_700_000_000, 0)}
	return NewService(nil, Stores{Machines: presentationMachines{}, SessionsLookup: repo}, clock), repo
}

func callAs(svc *Service, ref, secret string) (domain.Actor, error) {
	return svc.ResolveActor(context.Background(),
		authports.NewAuthCredentials("machine-value", ref, domain.RedactedString(secret), "", false, "", "", ""))
}

func TestResolveActorSessionSecret(t *testing.T) {
	t.Parallel()

	own, other := testSecret(t, 1), testSecret(t, 2)
	ended := time.Unix(1_600_000_000, 0)
	open := domain.SessionDetail{MachineID: 3, Session: domain.Session{ID: 71, Code: "open2"}}
	guarded := domain.SessionDetail{MachineID: 3, Session: domain.Session{ID: 72, Code: "guard", SecretHash: domain.HashSessionSecret(own)}}
	neighbor := domain.SessionDetail{MachineID: 3, Session: domain.Session{ID: 73, Code: "neigh", SecretHash: domain.HashSessionSecret(other)}}
	closed := domain.SessionDetail{MachineID: 3, Session: domain.Session{ID: 74, Code: "ended", SecretHash: domain.HashSessionSecret(own), EndedAt: &ended}}
	foreign := domain.SessionDetail{MachineID: 9, Session: domain.Session{ID: 75, Code: "forgn", SecretHash: domain.HashSessionSecret(own)}}

	cases := []struct {
		name    string
		session domain.SessionDetail
		secret  string
		status  int
		code    apiv3.RefusalCode
	}{
		{"unprotected, no secret", open, "", 0, ""},
		{"unprotected, a secret sent", open, own.Reveal(), 0, ""},
		{"unprotected, a malformed secret sent", open, "short", 0, ""},
		{"protected, its secret", guarded, own.Reveal(), 0, ""},
		{"protected, no secret", guarded, "", http.StatusUnauthorized, apiv3.CodeSessionSecretRequired},
		{"protected, blank secret", guarded, "  ", http.StatusUnauthorized, apiv3.CodeSessionSecretRequired},
		{"protected, malformed secret", guarded, "short", http.StatusUnauthorized, apiv3.CodeSessionSecretInvalid},
		{"protected, the stored hash", guarded, own.Hash(), http.StatusUnauthorized, apiv3.CodeSessionSecretInvalid},
		{"protected, the secret of another session", guarded, other.Reveal(), http.StatusUnauthorized, apiv3.CodeSessionSecretInvalid},
		{"ended, its secret", closed, own.Reveal(), http.StatusUnauthorized, apiv3.CodeSessionEnded},
		{"ended, no secret", closed, "", http.StatusUnauthorized, apiv3.CodeSessionEnded},
		{"another machine, no secret", foreign, "", http.StatusForbidden, apiv3.CodeForeignSession},
		{"another machine, its secret", foreign, own.Reveal(), http.StatusForbidden, apiv3.CodeForeignSession},
	}
	for _, tc := range cases {
		for refKind, ref := range map[string]string{"code": tc.session.Code, "number": strconv.FormatInt(tc.session.ID, 10)} {
			t.Run(tc.name+" by "+refKind, func(t *testing.T) {
				t.Parallel()
				svc, repo := presentationService(open, guarded, neighbor, closed, foreign)

				actor, err := callAs(svc, ref, tc.secret)

				if tc.code == "" {
					if err != nil || actor.Kind != domain.ActorSession || actor.SessionID != tc.session.ID {
						t.Fatalf("want session %d accepted, got %+v, %v", tc.session.ID, actor, err)
					}
					if len(repo.touched) != 1 {
						t.Fatalf("an accepted call must refresh the session once, got %v", repo.touched)
					}
					return
				}
				requireRefusal(t, err, tc.status, tc.code)
				if len(repo.touched) != 0 {
					t.Fatalf("a refused call must not refresh the session, got %v", repo.touched)
				}
				for _, value := range []string{own.Reveal(), own.Hash(), other.Reveal(), other.Hash()} {
					if strings.Contains(err.Error(), value) {
						t.Fatal("the refusal shows a secret or its hash")
					}
				}
			})
		}
	}
}

func requireRefusal(t *testing.T, err error, status int, code apiv3.RefusalCode) {
	t.Helper()
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("want a refusal, got %v", err)
	}
	if ref.Status != status || ref.Code != code {
		t.Fatalf("got %d %s, want %d %s", ref.Status, ref.Code, status, code)
	}
	if ref.Why == "" || ref.WhatToDo == "" {
		t.Fatalf("%s must say why and what to do", code)
	}
}

// A refused call leaves no trace in the refresh debounce either: the next
// accepted call refreshes the session at once.
func TestRefusedPresentationDoesNotDelayTheNextRefresh(t *testing.T) {
	t.Parallel()
	own := testSecret(t, 1)
	svc, repo := presentationService(domain.SessionDetail{MachineID: 3, Session: domain.Session{
		ID: 72, Code: "guard", SecretHash: domain.HashSessionSecret(own),
	}})

	_, err := callAs(svc, "guard", "")
	requireRefusal(t, err, http.StatusUnauthorized, apiv3.CodeSessionSecretRequired)
	if _, err := callAs(svc, "guard", own.Reveal()); err != nil {
		t.Fatal(err)
	}
	if len(repo.touched) != 1 || repo.touched[0] != 72 {
		t.Fatalf("want one refresh of session 72, got %v", repo.touched)
	}
}

func TestMachineCallIgnoresSessionSecret(t *testing.T) {
	t.Parallel()
	svc, _ := presentationService()
	for _, secret := range []string{"", testSecret(t, 1).Reveal()} {
		actor, err := callAs(svc, "", secret)
		if err != nil || actor.Kind != domain.ActorMachine || actor.MachineID != 3 {
			t.Fatalf("want the machine accepted, got %+v, %v", actor, err)
		}
	}
}
