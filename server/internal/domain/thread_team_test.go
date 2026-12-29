package domain

import (
	"testing"

	"odea/shared/apiv3"
)

const teamLeadID int64 = 1

func teamSession(id, requester int64) PulseTreeSessionInput {
	session := PulseTreeSessionInput{
		SessionID: id, AgentID: id, OwnerUserID: 1, Handle: "worker@box", State: SessionStateListening,
	}
	if requester > 0 {
		session.LaunchRequesterKind = "agent"
		session.LaunchRequesterSessID = &requester
		session.LaunchRequesterLabel = "launcher"
	}
	return session
}

func teamMember(id int64, open bool) ThreadTeamMember {
	return ThreadTeamMember{SessionID: id, Open: open, Launched: id != teamLeadID}
}

func buildTeam(sessions []PulseTreeSessionInput, ancestors []PulseTreeAncestorInput, members []ThreadTeamMember) apiv3.ThreadLaunches {
	trees := BuildPulseTreesWithScope(PulseTreeInput{
		CallerUserID: 1, Scope: PulseScopeAll, Sessions: sessions, Ancestors: ancestors,
	}).Trees
	return BuildThreadTeam(trees, members)
}

func TestBuildThreadTeamTwoLevels(t *testing.T) {
	team := buildTeam(
		[]PulseTreeSessionInput{teamSession(teamLeadID, 0), teamSession(2, teamLeadID), teamSession(3, 2)},
		nil,
		[]ThreadTeamMember{teamMember(teamLeadID, true), teamMember(2, true), teamMember(3, true)},
	)
	if len(team.Sessions) != 1 || team.Sessions[0].SessionID != 2 {
		t.Fatalf("roots = %+v, want session 2 alone without the outside launcher", team.Sessions)
	}
	if kids := team.Sessions[0].Children; len(kids) != 1 || kids[0].SessionID != 3 {
		t.Fatalf("children = %+v, want session 3", team.Sessions[0].Children)
	}
	if team.Sessions[0].Launcher == nil || team.Ended != 0 || team.Hidden != 0 || team.Omitted != 0 {
		t.Fatalf("team = %+v", team)
	}
}

func TestBuildThreadTeamHandedOffLauncher(t *testing.T) {
	predecessor, successor := int64(2), int64(4)
	heir := teamSession(successor, 0)
	heir.RelaunchOf = &predecessor
	team := buildTeam(
		[]PulseTreeSessionInput{teamSession(3, predecessor), heir},
		[]PulseTreeAncestorInput{{SessionID: predecessor, Ended: true, CanonicalSuccessorID: &successor}},
		[]ThreadTeamMember{
			{SessionID: predecessor, SuccessorID: &successor, Launched: true},
			teamMember(3, true),
			{SessionID: successor, RelaunchOf: &predecessor, Open: true, Launched: true},
		},
	)
	if len(team.Sessions) != 1 || team.Sessions[0].SessionID != successor || team.Ended != 0 {
		t.Fatalf("team = %+v, want the successor alone and nothing finished", team)
	}
	if kids := team.Sessions[0].Children; len(kids) != 1 || kids[0].SessionID != 3 {
		t.Fatalf("children = %+v, want the launch moved under the successor", kids)
	}
}

func TestBuildThreadTeamEndedLauncher(t *testing.T) {
	team := buildTeam(
		[]PulseTreeSessionInput{teamSession(3, 2)},
		[]PulseTreeAncestorInput{{SessionID: 2, Ended: true}},
		[]ThreadTeamMember{teamMember(2, false), teamMember(3, true)},
	)
	if len(team.Sessions) != 1 || team.Sessions[0].SessionID != 3 || team.Ended != 1 {
		t.Fatalf("team = %+v, want session 3 as a root and one finished", team)
	}
}

func TestBuildThreadTeamCycle(t *testing.T) {
	team := buildTeam(
		[]PulseTreeSessionInput{teamSession(2, 3), teamSession(3, 2)},
		nil,
		[]ThreadTeamMember{teamMember(2, true), teamMember(3, true)},
	)
	if len(team.Sessions) != 1 || len(team.Sessions[0].Children) != 1 || len(team.Sessions[0].Children[0].Children) != 0 {
		t.Fatalf("sessions = %+v, want the cycle broken once", team.Sessions)
	}
}

func TestBuildThreadTeamLimitAndHidden(t *testing.T) {
	var sessions []PulseTreeSessionInput
	var members []ThreadTeamMember
	for id := int64(2); id <= 51; id++ {
		sessions = append(sessions, teamSession(id, 0))
		members = append(members, teamMember(id, true))
	}
	sessions = append(sessions, teamSession(52, 2))
	members = append(members, teamMember(52, true), teamMember(53, true))
	team := buildTeam(sessions, nil, members)
	if len(team.Sessions) != ThreadTeamLimit || team.Omitted != 1 || team.Hidden != 1 {
		t.Fatalf("named %d, omitted %d, hidden %d, want 50, 1, 1", len(team.Sessions), team.Omitted, team.Hidden)
	}
	if len(team.Sessions[0].Children) != 0 {
		t.Fatalf("the deepest session is the one left out, got %+v", team.Sessions[0].Children)
	}
}
