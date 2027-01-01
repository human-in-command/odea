package domain

type LaunchBlockerReason string

// The machine is reachable, so saying no machine is connected would be false (#1039).
const (
	LaunchBlockerConnectedNoAgent LaunchBlockerReason = "connected_no_agent"
	LaunchBlockerConnectedNoTool  LaunchBlockerReason = "connected_no_accepted_tool"
	LaunchBlockerConnectedConsent LaunchBlockerReason = "connected_consent_required"
)

func AllLaunchBlockerReasons() []LaunchBlockerReason {
	return []LaunchBlockerReason{LaunchBlockerConnectedNoAgent, LaunchBlockerConnectedNoTool, LaunchBlockerConnectedConsent}
}

func (r LaunchBlockerReason) Valid() bool { return inList(r, AllLaunchBlockerReasons()) }

func IsFirstThread(hasAnyThread bool) bool {
	return !hasAnyThread
}

func LaunchMachineBlocker(alive bool, installations int, awaitingConsent, hasOffer bool) LaunchBlockerReason {
	if hasOffer || !alive {
		return ""
	}
	if installations <= 0 {
		return LaunchBlockerConnectedNoAgent
	}
	if awaitingConsent {
		return LaunchBlockerConnectedConsent
	}
	return LaunchBlockerConnectedNoTool
}
