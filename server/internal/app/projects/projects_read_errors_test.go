package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

var errStoreDown = errors.New("store down")

type readErrorStore struct {
	projectports.Repositories
	projectports.Projects
	sheetErr, linkedErr, machineErr error
}

func (s *readErrorStore) GetRepository(_ context.Context, id int64) (domain.Repository, error) {
	// Repository 99 is the one a session is linked to; the others are being merged.
	if id == 99 {
		return domain.Repository{ID: id}, s.linkedErr
	}
	return domain.Repository{ID: id, OwnerUserID: 9, CurrentVersion: 1}, nil
}

func (s *readErrorStore) GetRepositoryByCanonicalKey(context.Context, int64, string) (domain.Repository, bool, error) {
	return domain.Repository{}, false, nil
}

func (s *readErrorStore) GetRepositoryByName(context.Context, int64, string) (domain.Repository, bool, error) {
	return domain.Repository{}, false, nil
}

func (s *readErrorStore) CreateRepository(_ context.Context, r domain.Repository) (domain.Repository, error) {
	r.ID = 1
	return r, nil
}

func (s *readErrorStore) UpdateRepositorySpaces(context.Context, int64, int64, []string, bool, time.Time) error {
	return nil
}

func (s *readErrorStore) GetSessionRepoContext(context.Context, int64) (projectports.SessionRepoContext, error) {
	linked := int64(99)
	return projectports.SessionRepoContext{RepositoryID: &linked}, nil
}

type readErrorSheets struct {
	projectports.Sheets
	err error
}

func (s readErrorSheets) GetSheetVersion(context.Context, int64, int) (domain.RepositorySheetVersion, error) {
	return domain.RepositorySheetVersion{}, s.err
}

type readErrorMachines struct {
	projectports.PresenceActivity
	err error
}

func (s readErrorMachines) FindMachineByName(context.Context, int64, string) (domain.Machine, error) {
	return domain.Machine{}, s.err
}

func newReadErrorService(store *readErrorStore) *Service {
	return NewService(statusTx{}, Stores{
		Repositories:     store,
		Projects:         store,
		Sheets:           readErrorSheets{err: store.sheetErr},
		PresenceActivity: readErrorMachines{err: store.machineErr},
	}, ports.RealClock{})
}

// The stores have no write method: reaching one after a failed read panics.
func TestProjectsFailedReadsRefuse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	cases := map[string]struct {
		store readErrorStore
		call  func(*Service) error
	}{
		"merge target": {readErrorStore{sheetErr: errStoreDown}, func(s *Service) error {
			_, err := s.DeclareSame(ctx, op, 1, 2)
			return err
		}},
		"previous sheet version": {readErrorStore{sheetErr: errStoreDown}, func(s *Service) error {
			return s.writeSheetVersion(ctx, op, domain.Repository{ID: 1, CurrentVersion: 1}, domain.ShowableSheet{}, "active", SheetWriteInput{}, "human", nil, nil, time.Time{})
		}},
		"linked repository": {readErrorStore{linkedErr: errStoreDown}, func(s *Service) error {
			_, _, err := s.sessionContextCWDs(ctx, 3, 1)
			return err
		}},
		"machine of a new project": {readErrorStore{machineErr: errStoreDown}, func(s *Service) error {
			_, err := s.createProjectInTx(ctx, op, CreateProjectInput{Path: "/srv/app", AllSpaces: true}, "app", "active", "box", "local:box:app", nil, time.Time{})
			return err
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := tc.call(newReadErrorService(&tc.store))
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Status != 503 || !errors.Is(err, errStoreDown) {
				t.Fatalf("err = %v, want a 503 refusal wrapping the store failure", err)
			}
		})
	}
}

func TestProjectsAbsentRowsAreNotFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newReadErrorService(&readErrorStore{sheetErr: domain.ErrNotFound, linkedErr: domain.ErrNotFound, machineErr: domain.ErrNotFound})
	if ver, err := svc.currentSheetForWrite(ctx, domain.Repository{ID: 1, CurrentVersion: 1}); ver != nil || err != nil {
		t.Fatalf("currentSheetForWrite = %v, %v, want nil, nil", ver, err)
	}
	if _, matched, err := svc.sessionContextCWDs(ctx, 3, 1); matched || err != nil {
		t.Fatalf("sessionContextCWDs = %v, %v, want false, nil", matched, err)
	}
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	if _, err := svc.createProjectInTx(ctx, op, CreateProjectInput{Path: "/srv/app", AllSpaces: true}, "app", "active", "box", "local:box:app", nil, time.Time{}); err != nil {
		t.Fatalf("createProjectInTx = %v, want nil", err)
	}
}

func TestThreadSheetNamesAnUnreadVersion(t *testing.T) {
	t.Parallel()
	entry := &presentSheet{repo: domain.Repository{ID: 1, CurrentVersion: 1}}
	for _, tc := range []struct {
		err    error
		unread int
	}{{errStoreDown, 1}, {domain.ErrNotFound, 0}, {nil, 0}} {
		svc := newReadErrorService(&readErrorStore{sheetErr: tc.err})
		unread := shared.NewUnreadParts(nil)
		item, ok := svc.threadSheetItem(context.Background(), 1, entry, nil, false, false, true, unread)
		if !ok || len(unread.List()) != tc.unread || len(item.Unread) != tc.unread {
			t.Fatalf("sheet read %v: unread = %v, item = %v", tc.err, unread.List(), item.Unread)
		}
		if tc.unread == 1 && item.Unread[0] != apiv3.UnreadPartThreadSheet {
			t.Fatalf("unread part = %q", item.Unread[0])
		}
	}
}
