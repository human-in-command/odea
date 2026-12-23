package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	projectports "odea/server/internal/ports/projects"
	"odea/shared/apiv3"
)

// autoAnswerStore is an in-memory project threshold store: one global setting per
// user and one project setting, with the writes it received.
type autoAnswerStore struct {
	projectports.ProjectAutoAnswers
	global    domain.AutoAnswerSetting
	project   domain.AutoAnswerSetting
	writes    int
	lastWrite domain.AutoAnswerThreshold
}

func (s *autoAnswerStore) GetGlobalAutoAnswerSetting(_ context.Context, _ int64) (domain.AutoAnswerSetting, error) {
	return s.global, nil
}

func (s *autoAnswerStore) GetProjectAutoAnswerSetting(_ context.Context, _ int64) (domain.AutoAnswerSetting, error) {
	return s.project, nil
}

func (s *autoAnswerStore) SetProjectAutoAnswerThreshold(_ context.Context, _, _ int64, threshold domain.AutoAnswerThreshold, now time.Time) error {
	s.writes++
	s.lastWrite = threshold
	s.project = domain.AutoAnswerSetting{Threshold: threshold, SetAt: now}
	return nil
}

func (s *autoAnswerStore) CountProjectAutoAnswerFigures(_ context.Context, _, _ int64, minConfidence int) (domain.AutoAnswerFigures, error) {
	return domain.AutoAnswerFigures{Option1: minConfidence}, nil
}

func autoAnswerService(store *autoAnswerStore) *Service {
	repo := &statusReposStore{repo: domain.Repository{ID: 7, OwnerUserID: 9}}
	return NewService(statusTx{}, Stores{Repositories: repo, AutoAnswers: store}, fixedClock{})
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) }

func threshold(t apiv3.AutoAnswerThreshold) *apiv3.AutoAnswerThreshold { return &t }

func isRefusal(err error) bool {
	var ref *domain.Refusal
	return errors.As(err, &ref)
}

func TestSetProjectAutoAnswerAboveAndBelowGlobal(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	for _, tc := range []struct {
		name    string
		global  apiv3.AutoAnswerThreshold
		project apiv3.AutoAnswerThreshold
	}{
		{"project above global", apiv3.AutoAnswerThresholdFrom80, apiv3.AutoAnswerThresholdFrom95},
		{"project below global", apiv3.AutoAnswerThresholdFrom95, apiv3.AutoAnswerThresholdFrom80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &autoAnswerStore{global: domain.AutoAnswerSetting{Threshold: tc.global}}
			res, err := autoAnswerService(store).SetAutoAnswerProjectThreshold(context.Background(), owner, 7, threshold(tc.project))
			if err != nil {
				t.Fatalf("set: %v", err)
			}
			if store.writes != 1 || store.lastWrite != tc.project {
				t.Fatalf("stored %d writes of %q, want one of %q", store.writes, store.lastWrite, tc.project)
			}
			if res.Setting.Threshold == nil || *res.Setting.Threshold != tc.project {
				t.Fatalf("response threshold %v, want %q", res.Setting.Threshold, tc.project)
			}
			if res.Global.Threshold != tc.global {
				t.Fatalf("response global %q, want %q", res.Global.Threshold, tc.global)
			}
		})
	}
}

func TestSetProjectAutoAnswerSameAsGlobal(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	store := &autoAnswerStore{
		global:  domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom90},
		project: domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdNever},
	}
	res, err := autoAnswerService(store).SetAutoAnswerProjectThreshold(context.Background(), owner, 7, nil)
	if err != nil {
		t.Fatalf("set same as global: %v", err)
	}
	if store.lastWrite != "" {
		t.Fatalf("stored %q, want the empty value that follows the global threshold", store.lastWrite)
	}
	if res.Setting.Threshold != nil {
		t.Fatalf("response threshold %q, want null (same as global)", *res.Setting.Threshold)
	}
}

func TestAutoAnswerProjectSettingsCarriesThreeFigures(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	store := &autoAnswerStore{}
	res, err := autoAnswerService(store).AutoAnswerProjectSettings(context.Background(), owner, 7)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(res.Figures) != 3 {
		t.Fatalf("figures %d, want one per threshold that answers", len(res.Figures))
	}
	if res.Figures[0].Threshold != apiv3.AutoAnswerThresholdFrom95 || res.Figures[0].Option1 != 95 {
		t.Fatalf("first figures %+v, want from_95 counted at 95", res.Figures[0])
	}
}

// Only the human owner reads or changes a project's threshold. Anyone else gets the
// same "not found" as an unknown project, and nothing is written.
func TestAutoAnswerProjectOwnerOnly(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name  string
		actor domain.Actor
	}{
		{"another person", domain.Actor{Kind: domain.ActorOperator, UserID: 4}},
		{"an agent session of the owner", domain.Actor{Kind: domain.ActorSession, UserID: 9, SessionID: 3}},
		{"a gateway", domain.Actor{Kind: domain.ActorGateway, UserID: 9}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &autoAnswerStore{}
			svc := autoAnswerService(store)
			if _, err := svc.AutoAnswerProjectSettings(ctx, tc.actor, 7); !isRefusal(err) {
				t.Fatalf("read: got %v, want a refusal", err)
			}
			if _, err := svc.SetAutoAnswerProjectThreshold(ctx, tc.actor, 7, threshold(apiv3.AutoAnswerThresholdFrom80)); !isRefusal(err) {
				t.Fatalf("set: got %v, want a refusal", err)
			}
			if store.writes != 0 {
				t.Fatalf("%d writes by a refused actor", store.writes)
			}
		})
	}
}

func TestSetProjectAutoAnswerRefusesUnknownThreshold(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	store := &autoAnswerStore{}
	bad := apiv3.AutoAnswerThreshold("from_70")
	if _, err := autoAnswerService(store).SetAutoAnswerProjectThreshold(context.Background(), owner, 7, &bad); !isRefusal(err) {
		t.Fatalf("got %v, want a refusal", err)
	}
	if store.writes != 0 {
		t.Fatalf("%d writes for an unknown threshold", store.writes)
	}
}
