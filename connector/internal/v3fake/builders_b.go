package v3fake

import "odea/shared/apiv3"

// The answers of the operations tests that build on the defaults of
// builders.go: each returns its shared type with the fields a test reads
// completed. A list builder returns [] (not null) when it holds no item.

// Gateway is the guest gateway of thread 12, as the server lists it.
func Gateway(id int64, name string, state apiv3.GatewayState, expires string) apiv3.GatewayResponse {
	return apiv3.GatewayResponse{ID: id, ThreadID: 12, Name: name, State: state, ExpiresOn: expires}
}

// GatewayProposal is a change of a gateway that waits for the operator's approval.
func GatewayProposal(id int64, action apiv3.GatewayProposalAction, name string, state apiv3.GatewayProposalWireState, message string) apiv3.GatewayProposalResponse {
	return apiv3.GatewayProposalResponse{ID: id, ThreadID: 12, Action: action, Name: name, State: state, Message: message}
}

// GatewayList is the gateways of thread 12.
func GatewayList(gateways ...apiv3.GatewayResponse) apiv3.GatewayListResponse {
	return apiv3.GatewayListResponse{Gateways: append([]apiv3.GatewayResponse{}, gateways...)}
}

// Wakeup is wake-up number `number` of thread 88.
func Wakeup(number int, state apiv3.WakeupState, body string) apiv3.Wakeup {
	return apiv3.Wakeup{ID: int64(number), ThreadID: 88, Number: number, Body: body, State: state}
}

// WakeupCreated is the reply to the posting of a wake-up: its line, as `odea wakeup` prints it.
func WakeupCreated(line string) apiv3.CreateWakeupResponse {
	return apiv3.CreateWakeupResponse{Wakeup: Wakeup(1, apiv3.WakeupStateActive, "regarder le run"),
		SystemMessageID: 812, Line: line}
}

// WakeupList is the wake-ups of thread 88.
func WakeupList(items ...apiv3.Wakeup) apiv3.ListWakeupsResponse {
	return apiv3.ListWakeupsResponse{ThreadID: 88, Items: append([]apiv3.Wakeup{}, items...)}
}

// WakeupRemoved is the reply to the removal of wake-up `number` of thread 88.
func WakeupRemoved(number int) apiv3.DeleteWakeupResponse {
	return apiv3.DeleteWakeupResponse{ThreadID: 88, Number: number, Removed: true, SystemMessageID: 813}
}

// BlockVersion is version `version` of a block, as the versions of a block list it.
func BlockVersion(version int, operation apiv3.BlockVersionOperation, at, content string) apiv3.BlockVersionItem {
	return apiv3.BlockVersionItem{Version: version, Operation: operation, At: at, Content: &content}
}

// Spawn is the reply to a spawn: the launch action `id`, requested.
func Spawn(id int64) apiv3.LaunchResult {
	return apiv3.LaunchResult{ID: id, ActionID: id, State: apiv3.ActionStateRequested,
		Action: apiv3.Action{ID: id, State: apiv3.ActionStateRequested}}
}

// ThreadDetail is a thread as a participant reads it.
func ThreadDetail(id int64, subject string, state apiv3.ThreadState) apiv3.ThreadDetail {
	return apiv3.ThreadDetail{ID: id, Subject: subject, State: state,
		Participants: []apiv3.ThreadDetailParticipant{}}
}

// InviteAdded is the reply to an invitation of a participant: added to the
// thread, or already in it.
func InviteAdded(added bool, name string) apiv3.InviteAddedResponse {
	return apiv3.InviteAddedResponse{Added: added, ThreadID: 42, Participant: apiv3.Participant{Name: name}}
}

// InvitePending is the reply to an invitation that awaits the owner's approval.
func InvitePending(name string) apiv3.InvitePendingResponse {
	return apiv3.InvitePendingResponse{Pending: true, PendingInvitation: true, ThreadID: 42,
		Participant: apiv3.PendingParticipant{Name: name}}
}

// SessionList is the sessions the server lists for a connector.
func SessionList(sessions ...apiv3.Session) apiv3.ConnectorSessionsResponse {
	return apiv3.ConnectorSessionsResponse{Sessions: append([]apiv3.Session{}, sessions...)}
}

// PulseItems is the pulse of agents: one item per agent.
func PulseItems(items ...apiv3.PulseAgentItem) apiv3.PulseResponse {
	return apiv3.PulseResponse{Items: append([]apiv3.PulseAgentItem{}, items...)}
}

// PulseTrees is the pulse of people: one tree per person.
func PulseTrees(trees ...apiv3.PulsePersonTree) apiv3.PulseResponse {
	return apiv3.PulseResponse{Trees: append([]apiv3.PulsePersonTree{}, trees...)}
}

// Manifest is the update manifest of an agent version, one binary per target
// with its checksum (`shas` maps a target to its sha256).
func Manifest(version string, shas map[string]string) apiv3.OnboardingVersions {
	targets := make(map[string]apiv3.OnboardingTarget, len(shas))
	for target, sha := range shas {
		targets[target] = apiv3.OnboardingTarget{SHA256: sha}
	}
	return apiv3.OnboardingVersions{Version: version, Targets: targets}
}
