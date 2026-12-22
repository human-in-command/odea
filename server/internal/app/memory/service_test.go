package memory

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
)

type fakeThreadAccess struct {
	got domain.ThreadReadAccess
	err error
}

func (f fakeThreadAccess) ThreadReadAccess(context.Context, domain.Actor, int64) (domain.ThreadReadAccess, error) {
	return f.got, f.err
}

func TestAccessPassesKnownLevels(t *testing.T) {
	t.Parallel()
	for _, want := range []domain.ThreadReadAccess{
		{Level: domain.ThreadReadParticipant, ReadsFrom: 42},
		{Level: domain.ThreadReadFree},
		domain.NoThreadReadAccess(),
	} {
		got, err := NewService(fakeThreadAccess{got: want}, nil).Access(context.Background(), domain.Actor{}, 7)
		if err != nil || got != want {
			t.Errorf("Access = (%+v, %v), want %+v", got, err, want)
		}
	}
}

func TestAccessFailsClosed(t *testing.T) {
	t.Parallel()
	boom := errors.New("storage down")
	none := domain.NoThreadReadAccess()

	got, err := NewService(fakeThreadAccess{got: domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}, err: boom}, nil).
		Access(context.Background(), domain.Actor{}, 7)
	if !errors.Is(err, boom) || got != none {
		t.Errorf("on error: (%+v, %v), want none with the error", got, err)
	}
	got, err = NewService(fakeThreadAccess{got: domain.ThreadReadAccess{Level: "reader", ReadsFrom: 1}}, nil).
		Access(context.Background(), domain.Actor{}, 7)
	if err != nil || got != none {
		t.Errorf("unknown level: (%+v, %v), want none", got, err)
	}
	got, err = NewService(nil, nil).Access(context.Background(), domain.Actor{}, 7)
	if err != nil || got != none {
		t.Errorf("no access source: (%+v, %v), want none", got, err)
	}
	var nilSvc *Service
	if got, err = nilSvc.Access(context.Background(), domain.Actor{}, 7); err != nil || got != none {
		t.Errorf("nil service: (%+v, %v), want none", got, err)
	}
	got, _ = NewService(fakeThreadAccess{got: domain.ThreadReadAccess{Level: domain.ThreadReadFree, ReadsFrom: 9}}, nil).
		Access(context.Background(), domain.Actor{}, 7)
	if got != (domain.ThreadReadAccess{Level: domain.ThreadReadFree}) {
		t.Errorf("free access keeps a reading point: %+v", got)
	}
}
