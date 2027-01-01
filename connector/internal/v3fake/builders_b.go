package v3fake

import "odea/shared/apiv3"

// A list builder returns [] (not null) when it holds no item.

func Gateway(id int64, name string, state apiv3.GatewayState, expires string) apiv3.GatewayResponse {
	return apiv3.GatewayResponse{ID: id, ThreadID: 12, Name: name, State: state, ExpiresOn: expires}
}

func GatewayProposal(id int64, action apiv3.GatewayProposalAction, name string, state apiv3.GatewayProposalWireState, message string) apiv3.GatewayProposalResponse {
	return apiv3.GatewayProposalResponse{ID: id, ThreadID: 12, Action: action, Name: name, State: state, Message: message}
}

func GatewayList(gateways ...apiv3.GatewayResponse) apiv3.GatewayListResponse {
	return apiv3.GatewayListResponse{Gateways: append([]apiv3.GatewayResponse{}, gateways...)}
}

func Wakeup(number int, state apiv3.WakeupState, body string) apiv3.Wakeup {
	return apiv3.Wakeup{ID: int64(number), ThreadID: 88, Number: number, Body: body, State: state}
}

func WakeupCreated(line string) apiv3.CreateWakeupResponse {
	return apiv3.CreateWakeupResponse{Wakeup: Wakeup(1, apiv3.WakeupStateActive, "regarder le run"),
		SystemMessageID: 812, Line: line}
}

func WakeupList(items ...apiv3.Wakeup) apiv3.ListWakeupsResponse {
	return apiv3.ListWakeupsResponse{ThreadID: 88, Items: append([]apiv3.Wakeup{}, items...)}
}

func WakeupRemoved(number int) apiv3.DeleteWakeupResponse {
	return apiv3.DeleteWakeupResponse{ThreadID: 88, Number: number, Removed: true, SystemMessageID: 813}
}

func BlockVersion(version int, operation apiv3.BlockVersionOperation, at, content string) apiv3.BlockVersionItem {
	return apiv3.BlockVersionItem{Version: version, Operation: operation, At: at, Content: &content}
}

func Spawn(id int64) apiv3.LaunchResult {
	return apiv3.LaunchResult{ID: id, ActionID: id, State: apiv3.ActionStateRequested,
		Action: apiv3.Action{ID: id, State: apiv3.ActionStateRequested}}
}

func ThreadDetail(id int64, subject string, state apiv3.ThreadState) apiv3.ThreadDetail {
	return apiv3.ThreadDetail{ID: id, Subject: subject, State: state,
		Participants: []apiv3.ThreadDetailParticipant{}}
}

func InviteAdded(added bool, name string) apiv3.InviteAddedResponse {
	return apiv3.InviteAddedResponse{Added: added, ThreadID: 42, Participant: apiv3.Participant{Name: name}}
}

func InvitePending(name string) apiv3.InvitePendingResponse {
	return apiv3.InvitePendingResponse{Pending: true, PendingInvitation: true, ThreadID: 42,
		Participant: apiv3.PendingParticipant{Name: name}}
}

func SessionList(sessions ...apiv3.Session) apiv3.ConnectorSessionsResponse {
	return apiv3.ConnectorSessionsResponse{Sessions: append([]apiv3.Session{}, sessions...)}
}

func PulseTrees(trees ...apiv3.PulsePersonTree) apiv3.PulseResponse {
	return apiv3.PulseResponse{Trees: append([]apiv3.PulsePersonTree{}, trees...)}
}

func Manifest(version string, shas map[string]string) apiv3.OnboardingVersions {
	targets := make(map[string]apiv3.OnboardingTarget, len(shas))
	for target, sha := range shas {
		targets[target] = apiv3.OnboardingTarget{SHA256: sha}
	}
	return apiv3.OnboardingVersions{Version: version, Targets: targets}
}
