package launch

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestMachineProjectLaunchStateAgreesWithTheLaunch(t *testing.T) {
	const path = "/srv/app"
	caps := []byte(`{"repositories":[{"name":"app","path":"/srv/app","source":"session"}]}`)
	insts := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code", ToolAccountID: launchAccountPtr(1), Capabilities: caps},
		{ID: 2, MachineID: 10, Tool: "cursor-agent", ToolAccountID: launchAccountPtr(2), Capabilities: caps},
	}
	accounts := []domain.ToolAccount{{ID: 1, Provider: "Anthropic", ZDR: domain.ZDRMarkNo}, {ID: 2, Provider: "Cursor", ZDR: domain.ZDRMarkYes}}
	confirmed := []domain.InventoryChoice{{MachineID: 10, Kind: "repository", Key: path, State: "confirmed"}}
	clientZDR := domain.ProjectMarks{Name: "app", ClientZDR: true}
	cases := []struct {
		name      string
		toApprove bool
		choices   []domain.InventoryChoice
		marks     domain.ProjectMarks
	}{
		{"approved, no data rule", false, confirmed, domain.ProjectMarks{NoProject: true}},
		{"approved, client under ZDR with a ZDR tool", false, confirmed, clientZDR},
		{"declared to approve, not confirmed", true, nil, domain.ProjectMarks{NoProject: true}},
		{"declared to approve, confirmed", true, confirmed, domain.ProjectMarks{NoProject: true}},
		{"not approved", false, nil, domain.ProjectMarks{NoProject: true}},
	}
	actor := domain.Actor{UserID: 1, Kind: domain.ActorOperator}
	for _, tc := range cases {
		launchable := false
		for _, inst := range insts {
			if CheckRepositoryApproval(actor, 10, "devbox", inst.Tool, "app", path, insts, tc.choices) != nil {
				continue
			}
			if domain.CheckProjectTool(tc.marks, inst.Tool, insts, accounts) == nil {
				launchable = true
			}
		}
		got := domain.MachineProjectLaunchState("app", path, path, tc.toApprove, tc.choices, domain.PrepareDeclarations(insts), insts, tc.marks, accounts)
		if (got == apiv3.ProjectLaunchLaunchable) != launchable {
			t.Errorf("%s: screen says %q, the launch says launchable=%v", tc.name, got, launchable)
		}
	}
}

func launchAccountPtr(id int64) *int64 { return &id }
