package domain

import "testing"

func TestCanReadWorkingResourceMatrix(t *testing.T) {
	t.Parallel()

	// Table test covering owner, team member, organization guest, participant,
	// and a platform administrator who is none of these, against each of the
	// five working reads. Platform administrator privilege is not an input to
	// CanReadWorkingResource, so a non-member administrator has the exact same
	// relation (empty) as any other outsider.
	type callerCase struct {
		name string
		rel  WorkingReadRelation
		want map[WorkingReadKind]bool
	}

	cases := []callerCase{
		{
			name: "owner",
			rel:  WorkingReadRelation{Owner: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    true,
				WorkingReadActivityJournal:  true,
				WorkingReadAccountResources: true,
				WorkingReadProjectWork:      true,
			},
		},
		{
			name: "team_member",
			rel:  WorkingReadRelation{TeamMember: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
		{
			name: "team_member_in_shared_open_thread",
			rel:  WorkingReadRelation{TeamMember: true, SharedOpenThread: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      true,
			},
		},
		{
			name: "team_member_participants_only_thread",
			rel:  WorkingReadRelation{TeamMember: true, TeamParticipantsOnly: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       false,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
		{
			name: "org_guest",
			rel:  WorkingReadRelation{TeamMember: true, OrgGuest: true, SharedOpenThread: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       false,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
		{
			name: "org_guest_explicit_participant",
			rel:  WorkingReadRelation{TeamMember: true, OrgGuest: true, Participant: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
		{
			name: "participant",
			rel:  WorkingReadRelation{Participant: true, TeamParticipantsOnly: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
		{
			name: "participant_with_shared_open_thread",
			rel:  WorkingReadRelation{Participant: true, SharedOpenThread: true},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       true,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      true,
			},
		},
		{
			name: "platform_admin_outside_all_relations",
			rel:  WorkingReadRelation{},
			want: map[WorkingReadKind]bool{
				WorkingReadTeamThread:       false,
				WorkingReadServedWelcome:    false,
				WorkingReadActivityJournal:  false,
				WorkingReadAccountResources: false,
				WorkingReadProjectWork:      false,
			},
		},
	}

	allKinds := AllWorkingReadKinds()
	if len(allKinds) != 5 {
		t.Fatalf("AllWorkingReadKinds len = %d, want 5", len(allKinds))
	}

	for _, tc := range cases {
		for _, kind := range allKinds {
			if !kind.Valid() {
				t.Fatalf("kind %q should be valid", kind)
			}
			got := CanReadWorkingResource(kind, tc.rel)
			want := tc.want[kind]
			if got != want {
				t.Errorf("caller=%s kind=%s: CanReadWorkingResource = %v, want %v", tc.name, kind, got, want)
			}
		}
	}

	// Unknown read kind fails closed even for an owner.
	if CanReadWorkingResource(WorkingReadKind("unknown"), WorkingReadRelation{Owner: true}) {
		t.Error("unknown WorkingReadKind must be denied by default")
	}
	if WorkingReadKind("unknown").Valid() {
		t.Error("unknown WorkingReadKind must not be valid")
	}
}

func TestCanReadAdminResource(t *testing.T) {
	t.Parallel()

	adminOp := Actor{Kind: ActorOperator, UserID: 1, PlatformAdmin: true}
	regularOp := Actor{Kind: ActorOperator, UserID: 2, PlatformAdmin: false}
	adminMachine := Actor{Kind: ActorMachine, UserID: 1, MachineID: 10, PlatformAdmin: true}
	adminSession := Actor{Kind: ActorSession, UserID: 1, MachineID: 10, SessionID: 20, PlatformAdmin: true}
	gateway := Actor{Kind: ActorGateway, GatewayThreadID: 5, PlatformAdmin: true}
	anon := Actor{PlatformAdmin: true}

	for _, kind := range AllAdminReadKinds() {
		if !kind.Valid() {
			t.Fatalf("admin read kind %q should be valid", kind)
		}
		if !CanReadAdminResource(adminOp, kind) {
			t.Errorf("platform admin operator denied %q", kind)
		}
		for name, actor := range map[string]Actor{
			"regular_operator": regularOp,
			"machine":          adminMachine,
			"session":          adminSession,
			"gateway":          gateway,
			"anonymous":        anon,
		} {
			if CanReadAdminResource(actor, kind) {
				t.Errorf("%s must be denied %q", name, kind)
			}
		}
	}

	if CanReadAdminResource(adminOp, AdminReadKind("messages")) {
		t.Error("unknown AdminReadKind must be denied even for platform admin")
	}
	if AdminReadKind("messages").Valid() {
		t.Error("unknown AdminReadKind must not be valid")
	}
}

func TestAdminCardAgentFilteringKeepsTotalsAndOwnAgentsOnly(t *testing.T) {
	t.Parallel()

	cmdWin := BuildCommandUsageWindow(7,
		[]CommandUsageCount{
			{Command: "read", Outcome: CommandOutcomeOK, LeMS: 50, Uses: 10},
			{Command: "write", Outcome: CommandOutcomeRefused, Error: "not_received", LeMS: 100, Uses: 4},
		},
		[]CommandAgentCount{
			{AgentID: 1, OwnerUserID: 10, AgentHandle: "mine@box", Outcome: CommandOutcomeOK, Uses: 6},
			{AgentID: 2, OwnerUserID: 20, AgentHandle: "theirs@secret-host", Outcome: CommandOutcomeOK, Uses: 4},
			{AgentID: 3, OwnerUserID: 0, AgentHandle: "unowned@host", Outcome: CommandOutcomeRefused, Uses: 4},
		},
	)
	FilterCommandUsageAgentsForViewer(&cmdWin, 10)
	if cmdWin.Totals.Uses != 14 || cmdWin.Totals.Refused != 4 {
		t.Fatalf("command totals changed after viewer filter: %+v", cmdWin.Totals)
	}
	if len(cmdWin.ByCommand) != 2 {
		t.Fatalf("by_command len = %d, want 2", len(cmdWin.ByCommand))
	}
	if len(cmdWin.ByAgent) != 1 || cmdWin.ByAgent[0].AgentID != 1 || cmdWin.ByAgent[0].AgentHandle != "mine@box" {
		t.Fatalf("command by_agent = %+v, want only owner 10 agent", cmdWin.ByAgent)
	}

	condWin := BuildConductWindowReport(7,
		[]ConductRuleStats{
			{Rule: string(ConductRuleJournal), Reminded: 5, Followed: 3, Blocked: 1},
		},
		[]ConductAgentStats{
			{AgentID: 1, OwnerUserID: 10, AgentHandle: "mine@box", Reminded: 2, Followed: 2},
			{AgentID: 2, OwnerUserID: 20, AgentHandle: "theirs@secret-host", Reminded: 3, Followed: 1, Blocked: 1},
		},
	)
	FilterConductAgentsForViewer(&condWin, 10)
	if condWin.Totals.Reminded != 5 || condWin.Totals.Followed != 3 || condWin.Totals.Blocked != 1 {
		t.Fatalf("conduct totals changed after viewer filter: %+v", condWin.Totals)
	}
	if len(condWin.ByRule) != 1 {
		t.Fatalf("by_rule len = %d, want 1", len(condWin.ByRule))
	}
	if len(condWin.ByAgent) != 1 || condWin.ByAgent[0].AgentID != 1 || condWin.ByAgent[0].AgentHandle != "mine@box" {
		t.Fatalf("conduct by_agent = %+v, want only owner 10 agent", condWin.ByAgent)
	}

	if CanNameAgentInAdminCard(0, 0) {
		t.Error("zero viewer/owner IDs must never match")
	}
}
