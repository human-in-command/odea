package machines

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func machineProjects(repos []apiv3.MachineRepository) []domain.MachineProject {
	projects := make([]domain.MachineProject, 0, len(repos))
	for _, repo := range repos {
		projects = append(projects, domain.MachineProject{Checked: repo.Checked, Ignored: repo.Ignored, Missing: repo.Missing})
	}
	return projects
}
