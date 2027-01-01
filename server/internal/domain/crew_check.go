package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

const CrewNameMax = 100

func CheckCrew(name string, mode CrewMode) *Refusal {
	if !isFilledLine(name, CrewNameMax) {
		return planRefusal(PlanProblemCrewName, "crew", "", "name", "The name of the crew is empty, too long or on several lines.",
			fmt.Sprintf("Give a name on one line, %d characters at most.", CrewNameMax))
	}
	return CheckCrewMode(mode)
}

func CheckCrewMode(mode CrewMode) *Refusal {
	if !mode.Valid() {
		return planRefusal(PlanProblemCrewMode, "crew", "", "mode", fmt.Sprintf("%q is not a mode of a crew.", mode), "Choose observe or block.")
	}
	return nil
}

func CheckCrewModeChange(crew Crew, mode CrewMode) *Refusal {
	if refusal := CheckCrewMode(mode); refusal != nil {
		return refusal
	}
	if crew.Mode == mode {
		return Conflict(apiv3.CodeAlreadyDone, fmt.Sprintf("This crew is already in %s.", mode), "Nothing to do.")
	}
	return nil
}

func CheckVersionToFollow(version StructureVersion, record StructureRecord) *Refusal {
	if followed := record.FollowedVersion(); version.Number != followed {
		return staleStructure(fmt.Sprintf("A crew follows version %d of this structure, not version %d.", followed, version.Number))
	}
	return ValidateStructure(version.Snapshot().Structure)
}

func CheckReplacement(crew Crew, structureID int64, isWaiting bool) *Refusal {
	if crew.StructureID != structureID || isWaiting {
		return nil
	}
	return Conflict(apiv3.CodeAlreadyDone, "This crew already follows this structure.",
		"Choose another structure. To change this one, save a new version of it.")
}
