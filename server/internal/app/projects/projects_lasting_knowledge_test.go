package projects

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestSheetWritesAndRestoreCarryLastingKnowledge(t *testing.T) {
	repos := &statusReposStore{
		repo: domain.Repository{
			ID: 7, OwnerUserID: 9, DisplayName: "app",
			Status: string(domain.ProjectStatusActive), CurrentVersion: 1,
		},
	}
	sheets := &statusSheetsStore{
		versions: []domain.RepositorySheetVersion{
			{Version: 1, Title: "App", Status: string(domain.ProjectStatusActive), LastingKnowledge: "Decisions: docs/decisions."},
		},
	}
	svc := NewService(statusTx{}, Stores{
		Repositories:      repos,
		Projects:          &statusProjectsStore{repos: repos},
		Sheets:            sheets,
		Presence:          statusPresenceStore{},
		PresenceActivity:  statusPresenceActivityStore{},
		Alerts:            statusAlertsStore{},
		AlertResolution:   statusAlertResStore{},
		Drifts:            statusDriftsStore{},
		Governance:        statusGovStore{},
		ProjectMarks:      &statusMarksStore{repos: repos},
		RepositoryLookups: statusLookupStore{},
	}, ports.RealClock{})
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 9}
	empty, replacement := "", "  Tasks: the team's tracker.  "

	write := func(value *string, want string) {
		t.Helper()
		view, err := svc.WriteSheet(context.Background(), actor, 7, SheetWriteInput{Title: "App", Mission: "Build app", LastingKnowledge: value})
		if err != nil {
			t.Fatalf("WriteSheet: %v", err)
		}
		if got := view.Versions[0].LastingKnowledge; got != want {
			t.Fatalf("lasting_knowledge = %q, want %q", got, want)
		}
	}
	write(nil, "Decisions: docs/decisions.")
	write(&replacement, "Tasks: the team's tracker.")
	write(&empty, "")

	view, err := svc.RestoreVersion(context.Background(), actor, 7, 1, "")
	if err != nil {
		t.Fatalf("RestoreVersion: %v", err)
	}
	if got := view.Versions[0].LastingKnowledge; got != "Decisions: docs/decisions." {
		t.Fatalf("restored lasting_knowledge = %q", got)
	}

	twoLines := "one\ntwo"
	if _, err := svc.WriteSheet(context.Background(), actor, 7, SheetWriteInput{Title: "App", Mission: "Build app", LastingKnowledge: &twoLines}); err == nil {
		t.Fatal("two lines were accepted")
	}
}
