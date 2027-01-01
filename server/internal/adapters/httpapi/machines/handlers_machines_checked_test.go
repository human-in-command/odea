package machines

import (
	"context"
	"testing"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func TestMachineRepositoryCheckedFollowsTheLaunchRule(t *testing.T) {
	t.Parallel()
	const repoPath = "/srv/trusted/needs"
	choice := func(kind, key, state string) machinesports.MachineInventoryChoiceRow {
		return machinesports.MachineInventoryChoiceRow{MachineID: 1, Kind: kind, Key: key, State: state}
	}
	confirmedRoot := []machinesports.MachineInventoryChoiceRow{
		choice("root", "/srv/trusted", "confirmed"),
		choice("trusted_root", "/srv/trusted", "confirmed"),
	}
	cases := []struct {
		name        string
		toApprove   bool
		choices     []machinesports.MachineInventoryChoiceRow
		wantChecked bool
	}{
		{
			name:        "to approve under a trusted root, not confirmed",
			toApprove:   true,
			choices:     confirmedRoot,
			wantChecked: false,
		},
		{
			name:        "to approve under a trusted root, confirmed by the owner",
			toApprove:   true,
			choices:     append(append([]machinesports.MachineInventoryChoiceRow{}, confirmedRoot...), choice("repository", repoPath, "confirmed")),
			wantChecked: true,
		},
		{
			name:      "declared under a trusted root that is not confirmed",
			toApprove: false,
			choices: []machinesports.MachineInventoryChoiceRow{
				choice("root", "/srv/trusted", "detected"),
				choice("trusted_root", "/srv/trusted", "confirmed"),
			},
			wantChecked: false,
		},
		{
			name:        "declared under a confirmed trusted root, request to approve pending",
			toApprove:   false,
			choices:     append(append([]machinesports.MachineInventoryChoiceRow{}, confirmedRoot...), choice("repository", repoPath, "detected")),
			wantChecked: true,
		},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			snap := machinesapp.MachinesOverviewSnapshot{
				Machines: []machinesports.OverviewMachineRow{{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner"}},
				Choices:  tcase.choices,
			}
			capabilities := `{"repositories":[{"name":"needs","path":"/srv/trusted/needs","to_approve":` + map[bool]string{true: "true", false: "false"}[tcase.toApprove] + `}]}`
			insts := []machinesports.OverviewInstallationRow{{
				ID: 11, Tool: "claude-code", Capabilities: []byte(capabilities),
			}}
			idx := buildOverviewMachineIndexes(snap)
			instRes := buildMachineInstallationsAndRepos(1, insts, idx)
			handler := &Handler{}
			var machIdx *domain.ProjectIndex
			reposOut, _, _ := handler.buildMachineRepositories(
				context.Background(), 7, 1, domain.SpaceKeyAll, instRes.reposByKey, idx, &machIdx,
				machinesapp.NewUnreadParts(nil), nil,
			)
			var repoRow machineRepositoryJSON
			for _, candidate := range reposOut {
				if candidate.Key == repoPath {
					repoRow = candidate
				}
			}
			var choices []domain.InventoryChoice
			for _, row := range tcase.choices {
				choices = append(choices, domain.InventoryChoice{MachineID: row.MachineID, Kind: row.Kind, Key: row.Key, State: row.State})
			}
			inst := domain.Installation{ID: 11, MachineID: 1, Tool: "claude-code", Capabilities: insts[0].Capabilities}
			launch := domain.LaunchProjectStateOf("claude-code", []domain.Installation{inst}, "needs", repoPath, "", choices)
			if (launch == "approved") != tcase.wantChecked {
				t.Fatalf("launch = %s, want approved = %v", launch, tcase.wantChecked)
			}
			if repoRow.Checked != tcase.wantChecked {
				t.Fatalf("checked = %v, want %v (launch %s): %+v", repoRow.Checked, tcase.wantChecked, launch, repoRow)
			}
		})
	}
}
