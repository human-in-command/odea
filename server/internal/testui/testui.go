// Package testui builds the UI service for tests backed by PostgreSQL.
package testui

import (
	"odea/server/internal/adapters/postgres"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
)

// New wires the UI service with every store served by repo, as the server does.
func New(repo *postgres.UIRepo, clk ports.Clock, version string) *uiapp.Service {
	return uiapp.NewService(uiapp.Stores{
		Views:                 repo,
		OverviewViews:         repo,
		TeamContexts:          repo,
		ToolAccountActions:    repo,
		ToolAccountPrefs:      repo,
		MachineActions:        repo,
		MachineInventory:      repo,
		ThreadPermissions:     repo,
		ReconnectStreams:      repo,
		SessionCompact:        repo,
		ThreadSettings:        repo,
		RepoColors:            repo,
		JoinRequestsWrite:     repo,
		Launch:                repo,
		Erase:                 repo,
		Invitations:           repo,
		OrgAdmin:              repo,
		OrgInvitationsAdmin:   repo,
		OrgTeamsAdmin:         repo,
		OrgMembers:            repo,
		OrgAccountState:       repo,
		AvailabilitiesRead:    repo,
		TeamAgents:            repo,
		AvailabilityLiaison:   repo,
		AvailabilitiesWrite:   repo,
		MachineLaunchScope:    repo,
		Questions:             repo,
		Announcements:         repo,
		QuestionReminders:     repo,
		AutoAnswers:           repo,
		AutoAnswerSettings:    repo,
		ThreadAdmin:           repo,
		MessageThread:         repo,
		ForgeAliases:          repo,
		DataMarks:             repo,
		Boot:                  repo,
		Actions:               repo,
		Events:                repo,
		Presets:               repo,
		Account:               repo,
		People:                repo,
		PeopleAdmin:           repo,
		Machines:              repo,
		SessionMeta:           repo,
		AutoHandoff:           repo,
		Quotas:                repo,
		Recent:                repo,
		PresenceActivity:      repo,
		ForYouSections:        repo,
		ForYouThreads:         repo,
		OverviewSessions:      repo,
		OverviewActors:        repo,
		OverviewThreads:       repo,
		OverviewThreadMembers: repo,
		OverviewSharing:       repo,
		Browse:                repo,
		TeamVisibility:        repo,
		Visibility:            repo,
		ProjectIndex:          repo,
		ThreadContext:         repo,
	}, clk, version)
}
