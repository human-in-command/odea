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
		Views:               repo,
		TeamContexts:        repo,
		ToolAccountActions:  repo,
		MachineActions:      repo,
		Operations:          repo,
		ThreadSettings:      repo,
		Launch:              repo,
		Erase:               repo,
		Invitations:         repo,
		OrgAdmin:            repo,
		OrgMembers:          repo,
		AvailabilitiesRead:  repo,
		AvailabilitiesWrite: repo,
		Questions:           repo,
		QuestionReminders:   repo,
		ThreadAdmin:         repo,
		MessageThread:       repo,
		ForgeAliases:        repo,
		DataMarks:           repo,
		Boot:                repo,
		Actions:             repo,
		Events:              repo,
		Presets:             repo,
		Account:             repo,
		People:              repo,
		Machines:            repo,
		AutoHandoff:         repo,
		Quotas:              repo,
		Recent:              repo,
		ForYouSections:      repo,
		ForYouThreads:       repo,
		OverviewSessions:    repo,
		OverviewThreads:     repo,
		OverviewSharing:     repo,
		Browse:              repo,
		Visibility:          repo,
		ProjectIndex:        repo,
		ThreadContext:       repo,
	}, clk, version)
}
