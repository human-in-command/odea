package httpapi

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

func TestNewTestUIServiceWiresStubUIRepo(t *testing.T) {
	t.Parallel()
	if svc := newTestUIService(&stubUIRepo{}, ports.NewFakeClock(time.Unix(0, 0)), "test"); svc == nil {
		t.Fatal("expected non-nil ui service")
	}
}

type stubUIRepo struct {
	uiports.ViewsRepository
	forYou uiports.UIForYouData
}

func (s *stubUIRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}
func (s *stubUIRepo) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}

func newTestUIService(repo any, clk ports.Clock, version string) *uiapp.Service {
	var stores uiapp.Stores
	if repo != nil {
		stores.Views, _ = repo.(uiports.ViewsRepository)
		stores.TeamContexts, _ = repo.(ports.TeamContextRepository)
		stores.ToolAccountActions, _ = repo.(uiports.ToolAccountActionsRepository)
		stores.MachineActions, _ = repo.(uiports.MachineActionsRepository)
		stores.Operations, _ = repo.(uiports.UIOperationsRepository)
		stores.ThreadSettings, _ = repo.(uiports.UIThreadSettingsRepository)
		stores.Launch, _ = repo.(uiports.UILaunchRepository)
		stores.Erase, _ = repo.(uiports.UIEraseRepository)
		stores.Invitations, _ = repo.(uiports.UIInvitationsRepository)
		stores.OrgAdmin, _ = repo.(uiports.UIOrgAdminRepository)
		stores.OrgMembers, _ = repo.(uiports.UIOrgMembersRepository)
		stores.AvailabilitiesRead, _ = repo.(uiports.UIAvailabilitiesReadRepository)
		stores.AvailabilitiesWrite, _ = repo.(uiports.UIAvailabilitiesWriteRepository)
		stores.Questions, _ = repo.(uiports.UIQuestionsRepository)
		stores.QuestionReminders, _ = repo.(uiports.QuestionReminderRepository)
		stores.ThreadAdmin, _ = repo.(uiports.UIThreadAdminRepository)
		stores.MessageThread, _ = repo.(uiports.UIMessageThreadRepository)
		stores.ForgeAliases, _ = repo.(uiports.UIForgeAliasesRepository)
		stores.DataMarks, _ = repo.(uiports.UIDataMarksRepository)
		stores.Boot, _ = repo.(uiports.UIBootRepository)
		stores.Actions, _ = repo.(uiports.UIActionsRepository)
		stores.Events, _ = repo.(uiports.UIEventsRepository)
		stores.Presets, _ = repo.(uiports.UIPresetsRepository)
		stores.Account, _ = repo.(uiports.UIAccountRepository)
		stores.People, _ = repo.(uiports.UIPeopleRepository)
		stores.Machines, _ = repo.(uiports.UIMachinesRepository)
		stores.AutoHandoff, _ = repo.(uiports.UIAutoHandoffRepository)
		stores.Quotas, _ = repo.(uiports.UIQuotasRepository)
		stores.Recent, _ = repo.(uiports.UIRecentRepository)
		stores.ForYouSections, _ = repo.(uiports.UIForYouSectionsRepository)
		stores.ForYouThreads, _ = repo.(uiports.UIForYouThreadsRepository)
		stores.OverviewSessions, _ = repo.(uiports.UIOverviewSessionsRepository)
		stores.OverviewThreads, _ = repo.(uiports.UIOverviewThreadsRepository)
		stores.OverviewSharing, _ = repo.(uiports.UIOverviewSharingRepository)
		stores.Browse, _ = repo.(uiports.UIBrowseRepository)
		stores.Visibility, _ = repo.(uiports.UIVisibilityRepository)
		stores.ProjectIndex, _ = repo.(uiports.UIProjectIndexRepository)
		stores.ThreadContext, _ = repo.(uiports.UIThreadContextRepository)
	}
	return uiapp.NewService(stores, clk, version)
}
