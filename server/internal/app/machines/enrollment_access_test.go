package machines

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestEnrollmentAccessByActor(t *testing.T) {
	t.Parallel()
	owner := int64(2)
	cases := []struct {
		name    string
		actor   domain.Actor
		allowed bool
	}{
		{"targeted member", domain.Actor{Kind: domain.ActorOperator, UserID: owner, UserLogin: "alice"}, true},
		{"other member", domain.Actor{Kind: domain.ActorOperator, UserID: 3, UserLogin: "bob"}, false},
		{"administrator not targeted", domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserID: 1, UserLogin: "root"}, false},
	}
	gestures := map[string]func(*EnrollmentService, domain.Actor) error{
		"inspect": func(svc *EnrollmentService, actor domain.Actor) error {
			_, err := svc.GetEnrollmentByCode(context.Background(), actor, "abc234")
			return err
		},
		"approve": func(svc *EnrollmentService, actor domain.Actor) error {
			_, err := svc.ApproveEnrollmentWithOptions(context.Background(), actor, "abc234", ApproveEnrollmentOptions{})
			return err
		},
		"deny": func(svc *EnrollmentService, actor domain.Actor) error {
			_, err := svc.DenyEnrollment(context.Background(), actor, "abc234", "not mine")
			return err
		},
	}
	for _, tc := range cases {
		for gesture, run := range gestures {
			fake := &enrollGoldenFake{
				fail: map[string]error{"GetMachineByOwnerAndName": domain.ErrNotFound},
				enr: domain.Enrollment{ID: 7, State: "pending", OwnerUserID: &owner, MachineName: "devbox",
					Account: "alice", Kind: "machine", ExpiresAt: goldenNow.Add(time.Minute)},
			}
			err := run(fake.service(), tc.actor)
			if tc.allowed {
				if err != nil {
					t.Errorf("%s %s: %v", tc.name, gesture, err)
				}
				continue
			}
			unknown := &enrollGoldenFake{fail: map[string]error{"GetEnrollmentByUserCode": domain.ErrNotFound}}
			want := run(unknown.service(), tc.actor)
			var got, expected *domain.Refusal
			if !errors.As(err, &got) || !errors.As(want, &expected) {
				t.Fatalf("%s %s: %v, unknown code: %v", tc.name, gesture, err, want)
			}
			if got.HTTPStatus() != 404 || got.Code != apiv3.CodeUnknownCode || got.Why != expected.Why || got.WhatToDo != expected.WhatToDo {
				t.Errorf("%s %s: %+v, want the unknown code answer %+v", tc.name, gesture, got, expected)
			}
		}
	}
}
