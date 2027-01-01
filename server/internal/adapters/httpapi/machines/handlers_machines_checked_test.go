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
	trusted := []machinesports.MachineInventoryChoiceRow{
		{MachineID: 1, Kind: "root", Key: "/srv/trusted", State: "confirmed"},
		{MachineID: 1, Kind: "trusted_root", Key: "/srv/trusted", State: "confirmed"},
	}
	cases := []struct {
		name        string
		choices     []machinesports.MachineInventoryChoiceRow
		wantChecked bool
	}{
		{"to approve under a trusted root, not confirmed", trusted, false},
		{"to approve under a trusted root, confirmed by the owner", append(append([]machinesports.MachineInventoryChoiceRow{}, trusted...),
			machinesports.MachineInventoryChoiceRow{MachineID: 1, Kind: "repository", Key: repoPath, State: "confirmed"}), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := machinesapp.MachinesOverviewSnapshot{
				Machines: []machinesports.OverviewMachineRow{{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner"}},
				Choices:  tc.choices,
			}
			insts := []machinesports.OverviewInstallationRow{{
				ID: 11, Tool: "claude-code",
				Capabilities: []byte(`{"repositories":[{"name":"needs","path":"/srv/trusted/needs","to_approve":true}]}`),
			}}
			idx := buildOverviewMachineIndexes(snap)
			instRes := buildMachineInstallationsAndRepos(1, insts, idx)
			h := &Handler{}
			var machIdx *domain.ProjectIndex
			reposOut, _, _ := h.buildMachineRepositories(
				context.Background(), 7, 1, domain.SpaceKeyAll, instRes.reposByKey, idx, &machIdx,
				machinesapp.NewUnreadParts(nil),
			)
			var row machineRepositoryJSON
			for _, r := range reposOut {
				if r.Key == repoPath {
					row = r
				}
			}
			var choices []domain.InventoryChoice
			for _, c := range tc.choices {
				choices = append(choices, domain.InventoryChoice{MachineID: 1, Kind: c.Kind, Key: c.Key, State: c.State})
			}
			inst := domain.Installation{ID: 11, MachineID: 1, Tool: "claude-code", Capabilities: insts[0].Capabilities}
			launch := domain.LaunchProjectStateOf("claude-code", []domain.Installation{inst}, "needs", repoPath, "", choices)
			if (launch == "approved") != tc.wantChecked {
				t.Fatalf("launch = %s, want approved = %v", launch, tc.wantChecked)
			}
			if row.Checked != tc.wantChecked {
				t.Fatalf("checked = %v, want %v (launch %s): %+v", row.Checked, tc.wantChecked, launch, row)
			}
		})
	}
}
