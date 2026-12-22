package domain

import "testing"

// A project the connector declares with to_approve is refused by the server
// until the owner confirms that project: a trusted root covering it is not
// enough, because the machine judges it unapproved.
func TestRepositoryToApproveHoldsDeclaredToApproveUnderTrustedRoot(t *testing.T) {
	insts := []Installation{{
		ID: 1, MachineID: 10, Tool: "claude-code",
		Capabilities: []byte(`{"repositories":[
			{"name":"app-c","path":"/home/dev/trusted/app-c","source":"session","to_approve":true}
		]}`),
	}}
	trusted := []InventoryChoice{
		{MachineID: 10, Kind: "root", Key: "/home/dev/trusted", State: "confirmed"},
		{MachineID: 10, Kind: "trusted_root", Key: "/home/dev/trusted", State: "confirmed"},
	}
	if got := RepositoryToApprove("claude-code", insts, "app-c", "", trusted); got == nil {
		t.Fatal("declared to_approve under a trusted root must still require approval")
	}

	confirmed := append(trusted, InventoryChoice{
		MachineID: 10, Kind: "repository", Key: "/home/dev/trusted/app-c", State: "confirmed",
	})
	if got := RepositoryToApprove("claude-code", insts, "app-c", "", confirmed); got != nil {
		t.Fatalf("owner-confirmed project must be approved, got %+v", got)
	}
}

// An entry stored under the older needs_approval name still holds the declaration.
func TestRepositoryToApproveReadsStoredLegacyFlag(t *testing.T) {
	insts := []Installation{{
		ID: 1, MachineID: 10, Tool: "claude-code",
		Capabilities: []byte(`{"repositories_detail":[
			{"name":"app-d","path":"/home/dev/work/app-d","needs_approval":true}
		]}`),
	}}
	if got := RepositoryToApprove("claude-code", insts, "app-d", "", nil); got == nil {
		t.Fatal("stored needs_approval must still require approval")
	}
}
