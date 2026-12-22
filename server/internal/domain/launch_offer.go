package domain

import (
	"slices"
	"strings"

	"odea/shared/apiv3"
)

// LaunchMachineFacts is what a launch offer knows of one machine besides what
// the launch itself checks. A nil figure is unknown.
type LaunchMachineFacts struct {
	Name           string
	Offline        bool
	SessionsAtWork *int
	Load           *apiv3.MachineLoad
}

// LaunchMissingFor names what a machine lacks when its launch is refused with
// ref. declared and available count the tools installed on the machine and
// those its owner lets Odea launch.
func LaunchMissingFor(ref *Refusal, declared, available int) apiv3.LaunchMissing {
	code := apiv3.LaunchMissingRefused
	switch {
	case declared == 0:
		code = apiv3.LaunchMissingNoAgent
	// Before the count of available tools: a tool that waits is not one of them.
	case ref.Code == apiv3.CodeToolConsentRequired:
		code = apiv3.LaunchMissingToolConsentRequired
	case available == 0:
		code = apiv3.LaunchMissingNoAcceptedTool
	case ref.Code == apiv3.CodeRepositoryNotApproved, ref.Code == apiv3.CodeRepositoryNeedsApproval:
		code = apiv3.LaunchMissingProjectNotApproved
	case ref.Code == CodeClientZDRRequired:
		code = apiv3.LaunchMissingProjectToolsExcluded
	case ref.Code == apiv3.CodeToolToConfirm, ref.Code == apiv3.CodeToolExcluded, ref.Code == CodeAccountSuspended, refusesField(ref, "tool"):
		code = apiv3.LaunchMissingToolNotOffered
	case refusesField(ref, "model"):
		code = apiv3.LaunchMissingModelNotOffered
	case refusesField(ref, "isolation"):
		code = apiv3.LaunchMissingIsolationUnsupported
	}
	return apiv3.LaunchMissing{Code: code, Why: ref.Why}
}

func refusesField(ref *Refusal, name string) bool {
	return slices.ContainsFunc(ref.Fields, func(f apiv3.FieldProblem) bool { return f.Name == name })
}

// LaunchProjectStateOf is what a machine knows of the project named repo or
// folder, by the same matching as the approval the launch asks for. askedFolder
// is the folder the caller gave: one that no known project contains is unknown,
// not absent, unlike a project name.
func LaunchProjectStateOf(tool string, installations []Installation, repo, folder, askedFolder string, choices []InventoryChoice) apiv3.LaunchProjectState {
	aimed, key := aimedRepository(tool, installations, repo, folder, choices)
	if aimed == nil {
		if strings.TrimSpace(askedFolder) != "" {
			return apiv3.LaunchProjectUnknown
		}
		return apiv3.LaunchProjectAbsent
	}
	if repositoryApproved(aimed, key, choices) {
		return apiv3.LaunchProjectApproved
	}
	return apiv3.LaunchProjectNotApproved
}

// SortLaunchOffers puts the machines that can take the launch first, then orders
// by name. Load never ranks them: Odea picks no machine.
func SortLaunchOffers(offers []apiv3.LaunchOffer) {
	slices.SortStableFunc(offers, func(a, b apiv3.LaunchOffer) int {
		if able := len(a.Missing) == 0; able != (len(b.Missing) == 0) {
			if able {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Machine, b.Machine)
	})
}
