package messaging

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func TestVisibilityGrantsKeepAFailedReadApartFromARefusal(t *testing.T) {
	t.Parallel()
	refused, down := errors.New("refused"), errors.New("store down")
	answer := func(ok bool, err error) func() (bool, error) {
		return func() (bool, error) { return ok, err }
	}
	cases := map[string]struct {
		grants []func() (bool, error)
		want   error
	}{
		"granted":       {grants: []func() (bool, error){answer(false, nil), answer(true, nil)}},
		"refused":       {grants: []func() (bool, error){answer(false, nil)}, want: refused},
		"absent row":    {grants: []func() (bool, error){answer(false, domain.ErrNotFound), answer(true, nil)}},
		"unread grant":  {grants: []func() (bool, error){answer(false, down), answer(true, nil)}, want: down},
		"nothing to do": {want: refused},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := visibleWhenGranted(refused, tc.grants...); !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

type unreadOwnerIdentity struct {
	messagingports.AgentIdentityRepository
	err error
}

func (r unreadOwnerIdentity) GetAgentOwnerUserID(context.Context, int64) (int64, error) {
	return 0, r.err
}

func TestUnreadThreadCreatorOwnerIsNotTakenForNobody(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	svc := &Service{stores: Stores{AgentIdentity: unreadOwnerIdentity{err: down}}}
	if _, err := svc.removeTargetCreatorOwner(context.Background(), domain.Thread{CreatedBy: 4}, nil); !errors.Is(err, down) {
		t.Fatalf("err = %v, want %v", err, down)
	}
}
