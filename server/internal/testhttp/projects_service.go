package testhttp

import (
	"odea/server/internal/adapters/postgres"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/ports"
)

func NewTestProjectsService(tx ports.TxManager, repo *postgres.ProjectsRepo, clk ports.Clock) *projectsapp.Service {
	return projectsapp.NewService(tx, projectsapp.Stores{
		Projects:          repo,
		ProjectMarks:      repo,
		Repositories:      repo,
		RepositoryLookups: repo,
		RepositoryKeys:    repo,
		Sheets:            repo,
		ThreadSheets:      repo,
		Presence:          repo,
		PresenceActivity:  repo,
		Drifts:            repo,
		Alerts:            repo,
		AlertResolution:   repo,
		Governance:        repo,
		Services:          repo,
		ServiceAudiences:  repo,
		Spaces:            repo,
		SpaceMutations:    repo,
		Views:             repo,
		ViewLookups:       repo,
		Colors:            repo,
	}, clk)
}
