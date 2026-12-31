package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

// It is read from the installation's declaration, never inferred from a name.
const StarterMode = "starter"

type StarterLaunchRequest struct {
	FromInterface bool
	NewThread     bool
	ThreadID      int64
	Repo          string
	CWD           string
	GuideActive   bool
}

func CheckStarterLaunch(r StarterLaunchRequest) *Refusal {
	switch {
	case !r.FromInterface:
		return Forbidden(apiv3.CodeHumanOnly,
			"The starter folder is only for the first question of a person, from the interface.",
			"Launch the session in an approved project.")
	case strings.TrimSpace(r.Repo) != "" || strings.TrimSpace(r.CWD) != "" || r.ThreadID > 0 || !r.NewThread:
		return InvalidInput(apiv3.CodeInvalidField,
			"The starter folder is asked alone, for a new thread: not together with a project, a folder or an existing thread.",
			"Omit repository, folder and thread_id, and give new_thread.",
			apiv3.FieldProblem{Name: "starter", Problem: "cannot be combined with a project, a folder or an existing thread"})
	case !r.GuideActive:
		return Conflict(apiv3.CodeInvalidField,
			"The starter folder is only offered until an agent has replied to you once.",
			"Launch the session in an approved project from the New thread screen.")
	}
	return nil
}

func InstallationOffersStarter(rawCaps []byte) bool {
	var spawn apiv3.PresentCapability
	// An entry that is not a declaration object offers no mode.
	_ = json.Unmarshal(ReadCapabilities(rawCaps).Present[SpawnCapabilityKey], &spawn)
	return slices.Contains(spawn.Modes, StarterMode)
}

// The interface writes the sentence from the code.
func StarterUnavailableRefusal(machine, tool string) *Refusal {
	ref := Conflict(apiv3.CodeStarterUnavailable,
		fmt.Sprintf("The connector of machine %q cannot prepare a starter folder for %q.", machine, tool),
		"Update the Odea connector on that machine and check that git is installed, or launch the session in an approved project.")
	return ref.WithLaunchDetails(apiv3.LaunchRefusalDetails{
		ReasonCode: new(string(apiv3.CodeStarterUnavailable)),
		Tool:       new(tool),
		Machine:    new(machine),
	})
}
