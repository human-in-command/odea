package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

type colorStub struct {
	projectports.Projects
	projectports.Repositories
	projectports.Sheets
	launch  *int64
	written []string
}

func (s *colorStub) GetSessionRepoContext(context.Context, int64) (projectports.SessionRepoContext, error) {
	return projectports.SessionRepoContext{RepositoryID: s.launch}, nil
}

func (s *colorStub) GetRepository(_ context.Context, id int64) (domain.Repository, error) {
	return domain.Repository{ID: id, OwnerUserID: 9, DisplayName: "alpha", Status: "active"}, nil
}

func (s *colorStub) ListRepositories(context.Context, int64, bool) ([]domain.Repository, error) {
	return []domain.Repository{{ID: 7, DisplayName: "alpha", Status: "active"}, {ID: 8, DisplayName: "beta", Status: "active"}}, nil
}

func (s *colorStub) IsLiaisonSession(context.Context, int64) (bool, error) { return false, nil }

func (s *colorStub) ListProjectColors(context.Context, int64) ([]domain.RegisteredProjectColor, error) {
	return []domain.RegisteredProjectColor{{Key: "beta", Slot: 16}}, nil
}

func (s *colorStub) SetRepoColorSlot(_ context.Context, _ int64, repo string, _ int, setBy string, _ time.Time) error {
	s.written = append(s.written, repo+" by "+setBy)
	return nil
}

type directTx struct{}

func (directTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func (d directTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return d.WithinTx(ctx, fn)
}

func TestSetProjectColor(t *testing.T) {
	launch := int64(7)
	stub := &colorStub{launch: &launch}
	svc := NewService(directTx{}, Stores{Projects: stub, Repositories: stub, Sheets: stub, Colors: stub}, nil)
	actor := domain.Actor{
		Kind: domain.ActorSession, UserID: 9, SessionID: 3, SessionCode: "abcde",
		AgentName: "bot", MachineName: "box",
	}

	for name, tc := range map[string]struct {
		repoID int64
		color  apiv3.ProjectColorName
		code   apiv3.RefusalCode
	}{
		"another project": {8, "purple", apiv3.CodeNotLaunchProject},
		"unknown name":    {7, "white", apiv3.CodeInvalidField},
	} {
		_, err := svc.SetProjectColor(context.Background(), actor, tc.repoID, tc.color)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != tc.code || len(stub.written) != 0 {
			t.Fatalf("%s: err %v, written %v", name, err, stub.written)
		}
	}

	change, err := svc.SetProjectColor(context.Background(), actor, 7, "purple")
	if err != nil {
		t.Fatal(err)
	}
	if change.Slot != 16 || len(change.AlsoWornBy) != 1 || change.AlsoWornBy[0] != "beta" {
		t.Fatalf("change = %+v", change)
	}
	if len(stub.written) != 1 || stub.written[0] != "alpha by bot@box#abcde" {
		t.Fatalf("written = %v", stub.written)
	}
}
