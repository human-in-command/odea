package domain

import (
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type LaunchMachineFacts struct {
	Name           string
	Offline        bool
	SessionsAtWork *int
	Load           *apiv3.MachineLoad
}

func LaunchMissingFor(ref *Refusal, declared, available int) apiv3.LaunchMissing {
	code := apiv3.LaunchMissingRefused
	switch {
	case declared == 0:
		code = apiv3.LaunchMissingNoAgent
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

// A folder no known project contains is unknown, not absent, unlike a project name.
func LaunchProjectStateOf(tool string, installations []Installation, repo, folder, askedFolder string, choices []InventoryChoice) apiv3.LaunchProjectState {
	return launchProjectStateDeclared(tool, PrepareDeclarations(installations), repo, folder, askedFolder, choices)
}

func launchProjectStateDeclared(tool string, declared []DeclaredRepo, repo, folder, askedFolder string, choices []InventoryChoice) apiv3.LaunchProjectState {
	aimed, key := aimedRepository(tool, declared, repo, folder, choices)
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

// Load never ranks them: Odea picks no machine.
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
