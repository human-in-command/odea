package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func launchRepoCaps(name, path string) []byte {
	return []byte(`{"repositories":[{"name":"` + name + `","path":"` + path + `","source":"session"}]}`)
}

func launchAccountID(id int64) *int64 { return &id }

func TestMachineProjectLaunchStateFollowsTheLaunch(t *testing.T) {
	const path = "/home/dev/app"
	both := []Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code", ToolAccountID: launchAccountID(1), Capabilities: launchRepoCaps("app", path)},
		{ID: 2, MachineID: 10, Tool: "cursor-agent", ToolAccountID: launchAccountID(2), Capabilities: launchRepoCaps("app", path)},
	}
	confirmed := []InventoryChoice{{MachineID: 10, Kind: "repository", Key: path, State: "confirmed"}}
	excluded := []InventoryChoice{{MachineID: 10, Kind: "repository", Key: path, State: "excluded"}}
	trusted := []InventoryChoice{
		{MachineID: 10, Kind: "root", Key: "/home/dev", State: "confirmed"},
		{MachineID: 10, Kind: "trusted_root", Key: "/home/dev", State: "confirmed"},
	}
	clientMarks := ProjectMarks{Name: "client", ClientZDR: true}
	suspendedZDR := []ToolAccount{
		{ID: 1, Provider: "Anthropic", ZDR: ZDRMarkYes, Suspended: true},
		{ID: 2, Provider: "Cursor", ZDR: ZDRMarkYes, Suspended: true, AtZero: apiv3.AtZeroStops},
	}
	noZDR := []ToolAccount{{ID: 1, Provider: "Anthropic", ZDR: ZDRMarkNo}, {ID: 2, Provider: "Cursor", ZDR: ZDRMarkNo}}
	cursorZDR := []ToolAccount{{ID: 1, Provider: "Anthropic", ZDR: ZDRMarkNo}, {ID: 2, Provider: "Cursor", ZDR: ZDRMarkYes}}

	cases := []struct {
		name      string
		toApprove bool
		choices   []InventoryChoice
		insts     []Installation
		marks     ProjectMarks
		accounts  []ToolAccount
		want      apiv3.ProjectLaunchState
	}{
		{"excluded by the owner", false, excluded, both, ProjectMarks{NoProject: true}, nil, apiv3.ProjectLaunchExcluded},
		{"declared to approve waits for the owner", true, nil, both, ProjectMarks{NoProject: true}, nil, apiv3.ProjectLaunchToApprove},
		{"approved with a tool", false, confirmed, both, ProjectMarks{NoProject: true}, nil, apiv3.ProjectLaunchLaunchable},
		{"approved, no tool declares it", false, confirmed, nil, ProjectMarks{NoProject: true}, nil, apiv3.ProjectLaunchUnavailable},
		{"approved, the data rule refuses every tool", false, confirmed, both, clientMarks, noZDR, apiv3.ProjectLaunchUnavailable},
		{"approved, one tool passes the data rule", false, confirmed, both, clientMarks, cursorZDR, apiv3.ProjectLaunchLaunchable},
		{"declared to approve under a trusted root still waits", true, trusted, both, ProjectMarks{NoProject: true}, nil, apiv3.ProjectLaunchToApprove},
		{"a suspended or at-zero subscription does not change it", false, confirmed, both, clientMarks, suspendedZDR, apiv3.ProjectLaunchLaunchable},
	}
	for _, tc := range cases {
		got := MachineProjectLaunchState("app", path, path, tc.toApprove, tc.choices, PrepareDeclarations(tc.insts), tc.insts, tc.marks, tc.accounts)
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAggregateMachineLaunchDerivesFromProjectStates(t *testing.T) {
	cases := []struct {
		name        string
		states      []apiv3.ProjectLaunchState
		wantState   apiv3.MachineLaunchState
		wantLaunch  int
		wantCounted int
	}{
		{"no counted project", nil, apiv3.MachineLaunchNone, 0, 0},
		{"all launchable", []apiv3.ProjectLaunchState{apiv3.ProjectLaunchLaunchable, apiv3.ProjectLaunchLaunchable}, apiv3.MachineLaunchAll, 2, 2},
		{"some launchable", []apiv3.ProjectLaunchState{apiv3.ProjectLaunchLaunchable, apiv3.ProjectLaunchToApprove}, apiv3.MachineLaunchSome, 1, 2},
		{"none launchable", []apiv3.ProjectLaunchState{apiv3.ProjectLaunchExcluded}, apiv3.MachineLaunchNone, 0, 1},
	}
	for _, tc := range cases {
		state, launchable, counted := AggregateMachineLaunch(tc.states)
		if state != tc.wantState || launchable != tc.wantLaunch || counted != tc.wantCounted {
			t.Errorf("%s: got %q %d/%d, want %q %d/%d", tc.name, state, launchable, counted, tc.wantState, tc.wantLaunch, tc.wantCounted)
		}
	}
}

func TestNewProjectsStateCountsOnlyTheFoldersThatCount(t *testing.T) {
	cases := []struct {
		name        string
		roots       []apiv3.InventoryRoot
		wantState   apiv3.MachineLaunchState
		wantTrusted int
		wantCounted int
	}{
		{"no folder", nil, apiv3.MachineLaunchNone, 0, 0},
		{"every folder trusts", []apiv3.InventoryRoot{{State: "confirmed", TrustNew: true}, {State: "confirmed", TrustNew: true}}, apiv3.MachineLaunchAll, 2, 2},
		{"some folders trust", []apiv3.InventoryRoot{{State: "confirmed", TrustNew: true}, {State: "detected"}}, apiv3.MachineLaunchSome, 1, 2},
		{"a detected folder that trusts does not open at launch", []apiv3.InventoryRoot{{State: "detected", TrustNew: true}}, apiv3.MachineLaunchNone, 0, 1},
		{"an excluded folder counts nowhere", []apiv3.InventoryRoot{{State: "excluded", TrustNew: true}, {State: "confirmed"}}, apiv3.MachineLaunchNone, 0, 1},
	}
	for _, tc := range cases {
		state, trusted, counted := NewProjectsStateOf(tc.roots)
		if state != tc.wantState || trusted != tc.wantTrusted || counted != tc.wantCounted {
			t.Errorf("%s: got %q %d/%d, want %q %d/%d", tc.name, state, trusted, counted, tc.wantState, tc.wantTrusted, tc.wantCounted)
		}
	}
}

func TestLaunchProjectMarksOfWithoutIndexIsNoProject(t *testing.T) {
	if got := LaunchProjectMarksOf(nil, 10, "app", "/home/dev/app", nil); !got.NoProject {
		t.Fatalf("no index = %+v, want no project", got)
	}
}
