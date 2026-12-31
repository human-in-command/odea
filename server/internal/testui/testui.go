// Package testui builds the UI service for tests backed by PostgreSQL.
package testui

import (
	"odea/server/internal/adapters/postgres"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
)

// New wires the UI service with every store served by repo, as the server does.
func New(repo *postgres.UIRepo, clk ports.Clock, version string, extras ...func(*uiapp.Stores)) *uiapp.Service {
	stores := uiapp.Stores{
		Views:                    repo,
		OverviewViews:            repo,
		TeamContexts:             repo,
		ToolAccountActions:       repo,
		ToolAccountPrefs:         repo,
		ToolAccountCacheTTL:      repo,
		ToolAccountCredentials:   repo,
		MachineActions:           repo,
		MachineInventory:         repo,
		DecisionDelegations:      repo,
		DecisionDelegationLookup: repo,
		ThreadPermissions:        repo,
		ReconnectStreams:         repo,
		SessionCompact:           repo,
		ThreadSettings:           repo,
		RepoColors:               repo,
		Launch:                   repo,
		LaunchConsent:            repo,
		Erase:                    repo,
		Invitations:              repo,
		OrgAdmin:                 repo,
		OrgInvitationsAdmin:      repo,
		OrgTeamsAdmin:            repo,
		OrgMembers:               repo,
		OrgAccountState:          repo,
		AvailabilitiesRead:       repo,
		TeamAgents:               repo,
		AvailabilityLiaison:      repo,
		AvailabilitiesWrite:      repo,
		MachineLaunchScope:       repo,
		Questions:                repo,
		QuestionReminders:        repo,
		AutoAnswers:              repo,
		AutoAnswerSettings:       repo,
		MessageThread:            repo,
		ForgeAliases:             repo,
		DataMarks:                repo,
		Boot:                     repo,
		Actions:                  repo,
		Events:                   repo,
		Presets:                  repo,
		Account:                  repo,
		People:                   repo,
		PeopleAdmin:              repo,
		Machines:                 repo,
		SessionMeta:              repo,
		AutoHandoff:              repo,
		Quotas:                   repo,
		Recent:                   repo,
		PresenceActivity:         repo,
		ForYouSections:           repo,
		ForYouThreads:            repo,
		ForYouOwnerCards:         repo,
		ForYouHistory:            repo,
		OverviewSessions:         repo,
		OverviewActors:           repo,
		OverviewThreads:          repo,
		HistoryLives:             repo,
		OverviewThreadMembers:    repo,
		OverviewSharing:          repo,
		OverviewWork:             repo,
		Browse:                   repo,
		TeamVisibility:           repo,
		Visibility:               repo,
		ProjectIndex:             repo,
		ThreadContext:            repo,
	}
	for _, extra := range extras {
		extra(&stores)
	}
	return uiapp.NewService(stores, clk, version)
}

func Modes(repo *postgres.OrchestrationRepo, tx ports.TxManager) func(*uiapp.Stores) {
	return func(stores *uiapp.Stores) {
		stores.ToolAccountModes = repo
		stores.Tx = tx
	}
}
