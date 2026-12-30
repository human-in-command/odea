package machines

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestEnrollmentToAnAdministrationAccountIsAnUnknownAccount(t *testing.T) {
	t.Parallel()
	request := func(f *enrollGoldenFake) []string {
		_, err := f.service().RequestEnrollment(context.Background(), RequestEnrollmentInput{Machine: "devbox", Account: "admin-a"})
		if len(f.calls) != 1 {
			t.Fatalf("calls = %v, want the account lookup only", f.calls)
		}
		return describeOutcome(err, nil)
	}
	unknown := request(&enrollGoldenFake{fail: map[string]error{"GetUserByLogin": domain.ErrNotFound}})
	administration := request(&enrollGoldenFake{user: domain.User{ID: 3, Login: "admin-a", Kind: domain.AccountKindAdministration}})
	if !reflect.DeepEqual(unknown, administration) {
		t.Fatalf("answers differ:\nunknown:        %v\nadministration: %v", unknown, administration)
	}
}

func TestAdministrationAccountApprovesNoMachine(t *testing.T) {
	t.Parallel()
	f := &enrollGoldenFake{}
	actor := domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserID: 3, UserLogin: "admin-a", AccountKind: domain.AccountKindAdministration}
	_, err := f.service().ApproveEnrollmentWithOptions(context.Background(), actor, "ABC234", ApproveEnrollmentOptions{})
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeAdministrationAccount || len(f.calls) != 0 {
		t.Fatalf("err = %v, calls = %v", err, f.calls)
	}
}
