package domain

import (
	"strings"

	"odea/shared/apiv3"
)

type OwnerLaunchRules struct {
	Installations map[int64][]Installation
	Available     map[int64][]Installation
	Accounts      []ToolAccount
	Marks         *ProjectIndex
}

func MachineProjectLaunchState(name, path, key string, toApprove bool, choices []InventoryChoice, declared []DeclaredRepo, available []Installation, marks ProjectMarks, accounts []ToolAccount) apiv3.ProjectLaunchState {
	if inventoryChoiceState(cleanRepoPathKey(key), choices) == ChoiceStateExcluded {
		return apiv3.ProjectLaunchExcluded
	}
	if !RepositoryLaunchApproved(toApprove, key, choices) {
		return apiv3.ProjectLaunchToApprove
	}
	for _, inst := range available {
		if launchProjectStateDeclared(inst.Tool, declared, name, path, "", choices) != apiv3.LaunchProjectApproved {
			continue
		}
		if CheckProjectTool(marks, inst.Tool, available, accounts) == nil {
			return apiv3.ProjectLaunchLaunchable
		}
	}
	return apiv3.ProjectLaunchUnavailable
}

func LaunchProjectMarksOf(index *ProjectIndex, machineID int64, repo, cwd string, declared []DeclaredRepo) ProjectMarks {
	if index == nil || (strings.TrimSpace(repo) == "" && strings.TrimSpace(cwd) == "") {
		return ProjectMarks{NoProject: true}
	}
	folders := []string{cwd}
	if strings.TrimSpace(cwd) == "" {
		folders = append(DeclaredRepositoryPaths(declared, repo), "")
	}
	found := ProjectMarks{NoProject: true}
	for _, folder := range folders {
		marks := ProjectMarksOf(index, SessionProjectInput{CWD: folder, AgentRepo: repo, MachineID: machineID})
		if marks.ClientZDR {
			return marks
		}
		if found.NoProject {
			found = marks
		}
	}
	return found
}

func ProjectMarksOf(index *ProjectIndex, input SessionProjectInput) ProjectMarks {
	project, ok := index.Resolve(input)
	if !ok {
		return ProjectMarks{NoProject: true}
	}
	return project.Marks()
}

func AggregateMachineLaunch(states []apiv3.ProjectLaunchState) (state apiv3.MachineLaunchState, launchable, counted int) {
	counted = len(states)
	for _, projectState := range states {
		if projectState == apiv3.ProjectLaunchLaunchable {
			launchable++
		}
	}
	switch launchable {
	case 0:
		state = apiv3.MachineLaunchNone
	case counted:
		state = apiv3.MachineLaunchAll
	default:
		state = apiv3.MachineLaunchSome
	}
	return state, launchable, counted
}

func NewProjectsStateOf(roots []apiv3.InventoryRoot) (state apiv3.MachineLaunchState, trusted, counted int) {
	for _, root := range roots {
		if root.State != "confirmed" && root.State != "detected" {
			continue
		}
		counted++
		if root.State == "confirmed" && root.TrustNew {
			trusted++
		}
	}
	if trusted == 0 {
		return apiv3.MachineLaunchNone, 0, counted
	}
	if trusted == counted {
		return apiv3.MachineLaunchAll, trusted, counted
	}
	return apiv3.MachineLaunchSome, trusted, counted
}
