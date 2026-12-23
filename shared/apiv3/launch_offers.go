package apiv3

// LaunchMissingReason is one thing a machine lacks to take a launch. The list
// may grow: a reader shows a value it does not know as it is.
type LaunchMissingReason string

// Reasons a machine cannot take a launch.
const (
	LaunchMissingOffline              LaunchMissingReason = "offline"
	LaunchMissingNoAgent              LaunchMissingReason = "no_agent"
	LaunchMissingNoAcceptedTool       LaunchMissingReason = "no_accepted_tool"
	LaunchMissingToolNotOffered       LaunchMissingReason = "tool_not_offered"
	LaunchMissingModelNotOffered      LaunchMissingReason = "model_not_offered"
	LaunchMissingProjectAbsent        LaunchMissingReason = "project_absent"
	LaunchMissingProjectNotApproved   LaunchMissingReason = "project_not_approved"
	LaunchMissingProjectToolsExcluded LaunchMissingReason = "project_tools_excluded"
	LaunchMissingIsolationUnsupported LaunchMissingReason = "isolation_unsupported"
	// LaunchMissingToolConsentRequired is a tool that waits for the consent of
	// the machine's owner.
	LaunchMissingToolConsentRequired LaunchMissingReason = "tool_consent_required"
	// LaunchMissingRefused is any other refusal of the launch; its why says it.
	LaunchMissingRefused LaunchMissingReason = "refused"
)

// AllLaunchMissingReasons returns every reason known to this version.
func AllLaunchMissingReasons() []LaunchMissingReason {
	return []LaunchMissingReason{
		LaunchMissingOffline, LaunchMissingNoAgent, LaunchMissingNoAcceptedTool,
		LaunchMissingToolNotOffered, LaunchMissingModelNotOffered,
		LaunchMissingProjectAbsent, LaunchMissingProjectNotApproved,
		LaunchMissingProjectToolsExcluded, LaunchMissingIsolationUnsupported,
		LaunchMissingToolConsentRequired, LaunchMissingRefused,
	}
}

// LaunchProjectState is what a machine knows of the project of a launch.
type LaunchProjectState string

// Project states.
const (
	LaunchProjectApproved    LaunchProjectState = "approved"
	LaunchProjectNotApproved LaunchProjectState = "not_approved"
	LaunchProjectAbsent      LaunchProjectState = "absent"
	// LaunchProjectUnknown is a folder no known project contains: the machine
	// judges it at launch.
	LaunchProjectUnknown LaunchProjectState = "unknown"
)

// AllLaunchProjectStates returns every project state.
func AllLaunchProjectStates() []LaunchProjectState {
	return []LaunchProjectState{LaunchProjectApproved, LaunchProjectNotApproved, LaunchProjectAbsent, LaunchProjectUnknown}
}

// LaunchMissing is one reason, with the sentence of the refusal when there is one.
type LaunchMissing struct {
	Code LaunchMissingReason `json:"code"`
	Why  string              `json:"why,omitempty"`
}

// LaunchOffer is what one machine offers to a given launch. It is computed when
// asked and never stored. Load and SessionsAtWork are absent when unknown.
type LaunchOffer struct {
	Machine        string             `json:"machine"`
	Load           *MachineLoad       `json:"load,omitempty"`
	SessionsAtWork *int               `json:"sessions_at_work,omitempty"`
	Tools          []string           `json:"tools"`
	Project        LaunchProjectState `json:"project"`
	// Missing is empty when the machine can take the launch.
	Missing []LaunchMissing `json:"missing"`
}

// LaunchOffersResponse is returned by GET /api/v3/sessions/spawn/offers. It lists
// the machines of the owner the caller may launch on. OwnMachineOnly says the
// caller launches on its own machine only.
type LaunchOffersResponse struct {
	Offers         []LaunchOffer `json:"offers"`
	OwnMachineOnly bool          `json:"own_machine_only"`
}
