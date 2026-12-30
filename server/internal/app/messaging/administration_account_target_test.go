package messaging

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type loginLookup struct {
	user domain.User
	err  error
}

func (l loginLookup) GetUserByID(context.Context, int64) (domain.User, error) { return l.user, l.err }

func (l loginLookup) GetUserByLogin(context.Context, string) (domain.User, error) {
	return l.user, l.err
}

// Invitations and questions both find their recipient through resolveTarget.
func TestAdministrationAccountIsAnUnknownRecipient(t *testing.T) {
	t.Parallel()
	repo := newStubEntryReceiptRepo(domain.Thread{ID: 100})
	resolve := func(lookup loginLookup) error {
		svc := NewService(stubInlineTx{}, Stores{AgentResolution: repo, AgentIdentity: repo, TeamMembership: repo},
			lookup, nil, stubFixedClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)})
		_, err := svc.resolveTarget(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, "admin-a@odea")
		return err
	}
	unknown := resolve(loginLookup{err: domain.ErrNotFound})
	administration := resolve(loginLookup{user: domain.User{ID: 3, Login: "admin-a", State: "active", Kind: domain.AccountKindAdministration}})
	if unknown == nil || !reflect.DeepEqual(unknown, administration) {
		t.Fatalf("answers differ:\nunknown:        %v\nadministration: %v", unknown, administration)
	}
}
