package machines

import "odea/shared/apiv3"

var launchScopeBlockedParts = map[apiv3.UnreadPart]bool{
	apiv3.UnreadPartInstallations:       true,
	apiv3.UnreadPartMachineChoices:      true,
	apiv3.UnreadPartIgnoredRepositories: true,
	apiv3.UnreadPartProjectIndex:        true,
}

var folderScopeBlockedParts = map[apiv3.UnreadPart]bool{
	apiv3.UnreadPartConfirmedRoots: true,
	apiv3.UnreadPartMachineChoices: true,
}

func launchScopeBlocked(parts []apiv3.UnreadPart) bool {
	return anyUnread(parts, launchScopeBlockedParts)
}

func folderScopeBlocked(parts []apiv3.UnreadPart) bool {
	return anyUnread(parts, folderScopeBlockedParts)
}

func anyUnread(parts []apiv3.UnreadPart, blocked map[apiv3.UnreadPart]bool) bool {
	for _, part := range parts {
		if blocked[part] {
			return true
		}
	}
	return false
}
